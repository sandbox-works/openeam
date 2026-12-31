package accounts

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base32"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/oplog"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// ---------------------------------------------------------------------------
// Service accounts and access keys for other programs
//
// A key always belongs to a service account, never to a person. It has the
// role "read" or "deliver"; a delivery key writes only under its source and,
// if restricted, only for certain element types.
// Format: eak_<id>_<secret>. The id is not secret and names the key in
// administration and audit log; only the SHA-256 of the whole key is stored.
// The key itself never appears in the audit log, the log or a message.
// ---------------------------------------------------------------------------

const (
	TokenPrefix    = "eak_"
	TokenIDLen     = 12 // Base32 characters, about 60 bits, not secret
	tokenSecretLen = 32 // random bytes, 52 characters as Base32

	TokenMaxMonths     = 24 // maximum validity when creating and extending
	TokenDefaultMonths = 12 // suggestion in the UI
	TokenExpiryNotice  = 30 * 24 * time.Hour

	// Failed attempts with keys per sender address, separate from login. "#"
	// does not occur in usernames.
	TokenFailureName  = "#zugangsschlüssel"
	TokenMaxFailures  = 20
	TokenLockDuration = 15 * time.Minute

	tokenRejectNoteEvery = 24 * time.Hour // log rejected use at most once a day
	tokenTouch           = time.Minute    // write "last used" at most this often

	maxLabelLen = 80
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

func randomB32(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b32.EncodeToString(b)
}

// NewAPIToken creates the id and the complete key.
func NewAPIToken() (id, full string) {
	id = randomB32(8)[:TokenIDLen]
	return id, TokenPrefix + id + "_" + randomB32(tokenSecretLen)
}

// ParseAPIToken returns the id of a key in the correct form.
func ParseAPIToken(s string) (id string, ok bool) {
	rest, found := strings.CutPrefix(s, TokenPrefix)
	if !found {
		return "", false
	}
	id, secret, found := strings.Cut(rest, "_")
	if !found || len(id) != TokenIDLen || len(secret) != b32.EncodedLen(tokenSecretLen) {
		return "", false
	}
	for _, part := range []string{id, secret} {
		for _, r := range part {
			if !(r >= 'A' && r <= 'Z' || r >= '2' && r <= '7') {
				return "", false
			}
		}
	}
	return id, true
}

// tokenObject is the name of a key in the audit log, with id, never
// with the secret.
func tokenObject(k *model.APIToken) string {
	return lang.NewMsg("audit.token_object", "label", lang.QuoteArg(k.Label), "id", TokenPrefix+k.ID).In(lang.Default)
}

// TokenRoleLabel returns the display name of a key role in the language lng.
func TokenRoleLabel(lng, role string) string { return TokenRoleArg(role).In(lng) }

// TokenRoleArg returns the role of a key as a message value.
func TokenRoleArg(role string) lang.Arg {
	switch role {
	case model.TokenRead, model.TokenDeliver:
		return lang.ArgOf(lang.NewMsg("token.role.label." + role))
	}
	return lang.Arg{V: role}
}

// TypeLabels returns "IT-Systeme, Hardware" in the language lng.
func TypeLabels(lng string, ids []string) string { return TypesArg(ids).In(lng) }

// TypesArg returns types as a message value („IT-Systeme, Hardware“).
func TypesArg(ids []string) lang.Arg {
	out := make([]lang.Arg, len(ids))
	for i, id := range ids {
		out[i] = model.TypeArg(id)
	}
	return lang.JoinArg(out)
}

// tokenScope returns role, source and types as a summary text.
func tokenScope(k *model.APIToken) lang.Msg {
	switch {
	case k.Role != model.TokenDeliver:
		return lang.NewMsg("audit.token_scope.read", "role", TokenRoleArg(k.Role))
	case len(k.Types) > 0:
		return lang.NewMsg("audit.token_scope.deliver_types", "role", TokenRoleArg(k.Role), "source", lang.QuoteArg(k.Source), "types", TypesArg(k.Types))
	}
	return lang.NewMsg("audit.token_scope.deliver", "role", TokenRoleArg(k.Role), "source", lang.QuoteArg(k.Source))
}

// LastValidDay returns the last day on which the key is valid (ExpiresAt is
// the start of the following day in local time).
func LastValidDay(k *model.APIToken) time.Time { return k.ExpiresAt.Add(-time.Nanosecond) }

func fmtDay(t time.Time) string { return DayArg(t).In(lang.Default) }

// DayArg returns the day of a point in time (local time) as a message date.
func DayArg(t time.Time) lang.Arg { return lang.DateArg(t.Local().Format("2006-01-02")) }

// parseExpiry reads "YYYY-MM-DD": the key is valid up to and including this
// day (local time), at least until tomorrow, at most tokenMaxMonths
// from today.
func parseExpiry(s string, now time.Time) (time.Time, error) {
	d, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(s), time.Local)
	if err != nil {
		return time.Time{}, model.Reject("expires", "err.token.expiry_missing")
	}
	today := now.In(time.Local)
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.Local)
	if !d.After(today) {
		return time.Time{}, model.Reject("expires", "err.token.expiry_past")
	}
	if limit := today.AddDate(0, TokenMaxMonths, 0); d.After(limit) {
		return time.Time{}, model.Reject("expires", "err.token.expiry_too_far",
			"n", TokenMaxMonths, "date", lang.DateArg(limit.Format("2006-01-02")))
	}
	return d.AddDate(0, 0, 1), nil
}

// ---------------------------------------------------------------------------
// Service accounts
// ---------------------------------------------------------------------------

// NewServiceAccount holds the data for creating a service account.
type NewServiceAccount struct {
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
}

// CreateServiceAccount creates a service account: no password, no role, the
// same name space and the same name rules as for persons.
func CreateServiceAccount(tx store.AccountTx, admin *model.User, in NewServiceAccount, remote string, now time.Time) (*model.User, error) {
	name, err := NormalizeUsername(in.Username)
	if err != nil {
		return nil, err
	}
	if u, err := tx.UserByName(name); err != nil {
		return nil, err
	} else if u != nil {
		return nil, model.Reject("username", "err.service.name_taken", "name", name)
	}
	display := strings.TrimSpace(in.DisplayName)
	if display == "" {
		display = name
	}
	u := &model.User{ID: store.NewUUID(), Username: name, DisplayName: display, Kind: model.KindService, Active: true,
		AuthSource: AuthLocal, CreatedAt: now}
	if err := tx.PutUser(u); err != nil {
		return nil, err
	}
	return u, tx.AddAudit(AuditEntry(now, admin.ID, "service_account_created", name,
		lang.NewMsg("audit.service_account_created", "name", lang.QuoteArg(display)), remote))
}

// ServiceChange holds changes to a service account; nil means unchanged.
type ServiceChange struct {
	ID          string  `json:"id"`
	DisplayName *string `json:"displayName"`
	Active      *bool   `json:"active"`
}

// UpdateServiceAccount changes display name or lockout. The lockout makes all
// keys of the account invalid while it lasts.
func UpdateServiceAccount(tx store.AccountTx, admin *model.User, ch ServiceChange, remote string, now time.Time) error {
	u, err := tx.User(ch.ID)
	if err != nil {
		return err
	}
	if u == nil || u.Kind != model.KindService {
		return model.Reject("", "err.service.unknown")
	}
	var details []lang.Msg
	if ch.DisplayName != nil {
		d := strings.TrimSpace(*ch.DisplayName)
		if d == "" {
			d = u.Username
		}
		if d != u.DisplayName {
			details = append(details, lang.NewMsg("audit.change.display_name", "before", u.DisplayName, "after", d))
			u.DisplayName = d
		}
	}
	if ch.Active != nil && *ch.Active != u.Active {
		u.Active = *ch.Active
		n, err := UsableTokens(tx, u.ID, now)
		if err != nil {
			return err
		}
		if u.Active {
			details = append(details, lang.NewMsg("audit.change.service_unlocked", "count", n))
		} else {
			details = append(details, lang.NewMsg("audit.change.service_locked", "count", n))
		}
	}
	if len(details) == 0 {
		return nil
	}
	if err := tx.PutUser(u); err != nil {
		return err
	}
	return tx.AddAudit(AuditEntry(now, admin.ID, "service_account_changed", u.Username, AuditDetails(details), remote))
}

// UsableTokens counts the keys of the account that are neither revoked nor expired.
func UsableTokens(tx store.AccountTx, userID string, now time.Time) (int, error) {
	ks, err := tx.Tokens()
	if err != nil {
		return 0, err
	}
	n := 0
	for _, k := range ks {
		if k.UserID == userID && k.RevokedAt.IsZero() && k.ExpiresAt.After(now) {
			n++
		}
	}
	return n, nil
}

// ---------------------------------------------------------------------------
// Create, extend, revoke keys
// ---------------------------------------------------------------------------

// NewTokenRequest holds the data for creating a key.
type NewTokenRequest struct {
	UserID   string   `json:"userId"` // service account
	Label    string   `json:"label"`
	Role     string   `json:"role"`     // read or deliver
	Source   string   `json:"source"`   // deliver only
	Priority int      `json:"priority"` // only for a new source
	Types    []string `json:"types"`    // deliver only, empty = all
	Expires  string   `json:"expires"`  // YYYY-MM-DD, last valid day
	// Tenant is the tenant the key belongs to (multi-tenant mode); 0 in
	// single mode
	Tenant int64 `json:"tenant"`
}

// CreateAPIToken creates a key and returns it exactly once. A delivery key
// gets its source; if the source has no priority yet, the administrator sets
// the priority here. In single mode both sides are one file and one
// transaction. In multi-tenant mode the server runs the three steps itself:
// the key in the central file (CheckAPIToken, StoreAPIToken) inside the
// transaction of the tenant's data file (TokenSource), so that a failed key
// leaves no priority behind.
func CreateAPIToken(tx store.Tx, admin *model.User, in NewTokenRequest, remote string, now time.Time) (*model.APIToken, string, error) {
	k, owner, err := CheckAPIToken(tx, admin, in, now)
	if err != nil {
		return nil, "", err
	}
	if err := TokenSource(tx, k, in.Priority); err != nil {
		return nil, "", err
	}
	full, err := StoreAPIToken(tx, k, owner, admin, remote, now)
	return k, full, err
}

// CheckAPIToken checks the request for a key against the accounts and
// returns the key, not yet stored, and its service account.
func CheckAPIToken(tx store.AccountTx, admin *model.User, in NewTokenRequest, now time.Time) (*model.APIToken, *model.User, error) {
	owner, err := tx.User(in.UserID)
	if err != nil {
		return nil, nil, err
	}
	if owner == nil || owner.Kind != model.KindService {
		return nil, nil, model.Reject("userId", "err.token.owner_missing")
	}
	if !owner.Active {
		return nil, nil, model.Reject("userId", "err.token.owner_locked", "name", owner.Username)
	}
	label := strings.TrimSpace(in.Label)
	if label == "" {
		return nil, nil, model.Reject("label", "err.token.label_missing")
	}
	if utf8.RuneCountInString(label) > maxLabelLen {
		return nil, nil, model.Reject("label", "err.token.label_too_long", "n", maxLabelLen)
	}
	expires, err := parseExpiry(in.Expires, now)
	if err != nil {
		return nil, nil, err
	}
	k := &model.APIToken{UserID: owner.ID, Label: label, Role: in.Role, Types: []string{},
		CreatedAt: now, CreatedBy: admin.ID, ExpiresAt: expires, TenantID: in.Tenant}
	switch in.Role {
	case model.TokenRead:
		if model.Trim(in.Source) != "" || len(in.Types) > 0 {
			return nil, nil, model.Reject("role", "err.token.read_with_source")
		}
	case model.TokenDeliver:
		src := model.Trim(in.Source)
		if src == "" {
			return nil, nil, model.Reject("source", "err.token.source_missing")
		}
		if model.IsManualSource(src) {
			return nil, nil, model.Reject("source", "err.token.source_manual", "source", model.SourceArg(model.ManualSource))
		}
		k.Source = src
		seen := map[string]bool{}
		for _, id := range in.Types {
			if model.TypeByID(id) == nil {
				return nil, nil, model.Reject("types", "err.token.type_unknown", "type", id)
			}
			if !seen[id] {
				seen[id] = true
				k.Types = append(k.Types, id)
			}
		}
	default:
		return nil, nil, model.Reject("role", "err.token.role_unknown")
	}
	return k, owner, nil
}

// TokenSource gives the source of a delivery key its priority in the data file
// if it has none yet; without a valid priority the key is rejected. Read keys
// need nothing here.
func TokenSource(tx store.DataTx, k *model.APIToken, priority int) error {
	if k.Role != model.TokenDeliver {
		return nil
	}
	prio, err := tx.Sources()
	if err != nil {
		return err
	}
	if _, known := prio[k.Source]; known {
		return nil
	}
	if priority < 1 || priority > 100 {
		return model.Reject("priority", "err.token.source_new", "source", lang.QuoteArg(k.Source))
	}
	return tx.SetSource(k.Source, priority)
}

// StoreAPIToken gives the key its ID and secret, stores it with the hash
// only and logs it; it returns the full key, shown exactly once.
func StoreAPIToken(tx store.AccountTx, k *model.APIToken, owner, admin *model.User, remote string, now time.Time) (string, error) {
	var full string
	for {
		k.ID, full = NewAPIToken()
		if ex, err := tx.Token(k.ID); err != nil {
			return "", err
		} else if ex == nil {
			break
		}
	}
	k.SecretHash = TokenHash(full)
	if err := tx.PutToken(k); err != nil {
		return "", err
	}
	return full, tx.AddAudit(AuditEntry(now, admin.ID, "token_created", tokenObject(k),
		lang.NewMsg("audit.token_created", "owner", owner.Username, "scope", tokenScope(k), "date", DayArg(LastValidDay(k))), remote))
}

// TokenChange changes the expiry date or revokes.
type TokenChange struct {
	ID      string  `json:"id"`
	Expires *string `json:"expires"` // YYYY-MM-DD
	Revoke  bool    `json:"revoke"`
}

// revokeToken revokes key k for good and logs it.
func revokeToken(tx store.AccountTx, k *model.APIToken, by, remote string, now time.Time) error {
	k.RevokedAt, k.RevokedBy = now, by
	if err := tx.PutToken(k); err != nil {
		return err
	}
	return tx.AddAudit(AuditEntry(now, by, "token_revoked", tokenObject(k), lang.NewMsg("audit.token_revoked"), remote))
}

// UpdateAPIToken extends or revokes a key. A revocation takes effect at once
// and cannot be undone.
func UpdateAPIToken(tx store.AccountTx, admin *model.User, ch TokenChange, remote string, now time.Time) error {
	k, err := tx.Token(ch.ID)
	if err != nil {
		return err
	}
	if k == nil {
		return model.Reject("", "err.token.unknown")
	}
	if !k.RevokedAt.IsZero() {
		return model.Reject("", "err.token.revoked_final")
	}
	if ch.Revoke {
		return revokeToken(tx, k, admin.ID, remote, now)
	}
	if ch.Expires == nil {
		return nil
	}
	expires, err := parseExpiry(*ch.Expires, now)
	if err != nil {
		return err
	}
	if expires.Equal(k.ExpiresAt) {
		return nil
	}
	before := DayArg(LastValidDay(k))
	k.ExpiresAt = expires
	if k.ExpiresAt.Sub(now) > TokenExpiryNotice {
		k.ExpiryNotedAt = time.Time{} // the notice comes again before the new expiry
	}
	if err := tx.PutToken(k); err != nil {
		return err
	}
	return tx.AddAudit(AuditEntry(now, admin.ID, "token_changed", tokenObject(k),
		lang.NewMsg("audit.token_changed", "before", before, "after", DayArg(LastValidDay(k))), remote))
}

// States of a key as keys; shown via the language file (token.state.<state>).
const (
	TokenValid    = "valid"
	TokenExpiring = "expiring"
	TokenExpired  = "expired"
	TokenRevoked  = "revoked"
	TokenOwnerOff = "owner_locked"
)

// TokenState returns the state of a key at the time now.
func TokenState(k *model.APIToken, owner *model.User, now time.Time) string {
	switch {
	case !k.RevokedAt.IsZero():
		return TokenRevoked
	case !k.ExpiresAt.After(now):
		return TokenExpired
	case owner == nil || !owner.Active:
		return TokenOwnerOff
	case k.ExpiresAt.Sub(now) <= TokenExpiryNotice:
		return TokenExpiring
	}
	return TokenValid
}

// NoteExpiringTokens writes "expires soon" into the audit log once for each
// valid key that expires within the next 30 days.
// Runs at start and daily after that.
func NoteExpiringTokens(tx store.AccountTx, now time.Time) (int, error) {
	ks, err := tx.Tokens()
	if err != nil {
		return 0, err
	}
	n := 0
	for _, k := range ks {
		if !k.ExpiryNotedAt.IsZero() || !k.RevokedAt.IsZero() || !k.ExpiresAt.After(now) ||
			k.ExpiresAt.Sub(now) > TokenExpiryNotice {
			continue
		}
		owner, err := tx.User(k.UserID)
		if err != nil {
			return n, err
		}
		if owner == nil || !owner.Active {
			continue
		}
		k.ExpiryNotedAt = now
		if err := tx.PutToken(k); err != nil {
			return n, err
		}
		if err := tx.AddAudit(AuditEntry(now, k.UserID, "token_expiring", tokenObject(k),
			lang.NewMsg("audit.token_expiring", "date", DayArg(LastValidDay(k))), "")); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// ---------------------------------------------------------------------------
// Check keys (per request)
// ---------------------------------------------------------------------------

// TokenAuth is a checked key with its service account.
type TokenAuth struct {
	Token *model.APIToken
	User  *model.User
}

// TokenReject is a rejection with a fixed code for the API error form
// (HTTP 401, 409 or 429). Message never names the key.
type TokenReject struct {
	Status     int
	Code       string
	Message    lang.Msg
	RetryAfter time.Duration
}

const MsgBadToken = "err.token.invalid"

// AuthenticateToken checks a key from the Authorization header.
// Rejected keys are not an error, so that counters and audit log are stored
// in the same (writing) transaction; error only for store failures.
//
// Order: first the lockout of the address, then the key. Expired or revoked is
// reported only with the correct secret; a wrong secret for a known id looks
// like an unknown one.
func AuthenticateToken(tx store.AccountTx, raw, remote string, now time.Time) (*TokenAuth, *TokenReject, error) {
	f, err := tx.LoginFailure(TokenFailureName, remote)
	if err != nil {
		return nil, nil, err
	}
	if f != nil && f.LockedUntil.After(now) {
		return nil, lockedReject(f.LockedUntil, now), nil
	}
	h := TokenHash(raw) // always compute, same work for every response
	id, ok := ParseAPIToken(raw)
	var k *model.APIToken
	if ok {
		if k, err = tx.Token(id); err != nil {
			return nil, nil, err
		}
	}
	if k == nil || subtle.ConstantTimeCompare([]byte(h), []byte(k.SecretHash)) != 1 {
		rej, err := failedToken(tx, f, remote, now)
		return nil, rej, err
	}
	owner, err := tx.User(k.UserID)
	if err != nil {
		return nil, nil, err
	}
	rej := tokenUnusable(k, owner, now)
	if rej != nil {
		if k.RejectedNotedAt.IsZero() || now.Sub(k.RejectedNotedAt) >= tokenRejectNoteEvery {
			k.RejectedNotedAt = now
			if err := tx.PutToken(k); err != nil {
				return nil, nil, err
			}
			why := lang.NewMsg("audit.token_rejected.revoked", "remote", remote)
			if rej.Code == "token_expired" {
				why = lang.NewMsg("audit.token_rejected.expired", "date", DayArg(LastValidDay(k)), "remote", remote)
			}
			if err := tx.AddAudit(AuditEntry(now, k.UserID, "token_rejected", tokenObject(k), why, remote)); err != nil {
				return nil, nil, err
			}
		}
		return nil, rej, nil
	}
	if rej, err := tenantReject(tx, k); err != nil || rej != nil {
		return nil, rej, err
	}
	if now.Sub(k.LastUsedAt) >= tokenTouch || k.LastUsedFrom != remote {
		k.LastUsedAt, k.LastUsedFrom = now, remote
		if err := tx.PutToken(k); err != nil {
			return nil, nil, err
		}
	}
	return &TokenAuth{Token: k, User: owner}, nil, nil
}

// tokenUnusable says why a key with the right secret may not be used
// (revoked, service account locked or gone, expired); nil if it may.
func tokenUnusable(k *model.APIToken, owner *model.User, now time.Time) *TokenReject {
	switch {
	case !k.RevokedAt.IsZero() || owner == nil || !owner.Active || owner.Kind != model.KindService:
		return &TokenReject{Status: 401, Code: "token_revoked", Message: lang.NewMsg("err.token.revoked")}
	case !k.ExpiresAt.After(now):
		return &TokenReject{Status: 401, Code: "token_expired",
			Message: lang.NewMsg("err.token.expired", "date", lang.DateArg(LastValidDay(k).In(time.Local).Format("2006-01-02")))}
	}
	return nil
}

// tenantReject says why a key with the right secret that is neither revoked
// nor expired may not be used because of its tenant (multi-tenant mode): an
// archived tenant answers 409 tenant_archived, the key works again once the
// tenant is active. A deleted or unknown tenant answers like a revoked key;
// deleting revokes the keys, this is the guard behind it.
func tenantReject(tx store.AccountTx, k *model.APIToken) (*TokenReject, error) {
	if k.TenantID == 0 {
		return nil, nil
	}
	t, err := tx.Tenant(k.TenantID)
	switch {
	case err != nil:
		return nil, err
	case t == nil || t.Status == model.TenantDeleted:
		return &TokenReject{Status: 401, Code: "token_revoked", Message: lang.NewMsg("err.token.revoked")}, nil
	case t.Status == model.TenantArchived:
		return &TokenReject{Status: 409, Code: "tenant_archived", Message: lang.NewMsg("err.tenant.archived_now")}, nil
	}
	return nil, nil
}

// TokenStillUsable checks a key that was accepted at the start of a request
// once more, right before a write is saved: if the key was revoked, its
// service account locked or the key expired in the meantime, it returns the
// rejection and the write is rolled back. Read only; no audit entry (the next
// request with the key writes it).
func TokenStillUsable(tx store.AccountTx, id string, now time.Time) (*TokenReject, error) {
	k, err := tx.Token(id)
	if err != nil {
		return nil, err
	}
	if k == nil {
		return &TokenReject{Status: 401, Code: "token_revoked", Message: lang.NewMsg("err.token.revoked")}, nil
	}
	owner, err := tx.User(k.UserID)
	if err != nil {
		return nil, err
	}
	if rej := tokenUnusable(k, owner, now); rej != nil {
		return rej, nil
	}
	return tenantReject(tx, k)
}

func lockedReject(until, now time.Time) *TokenReject {
	return &TokenReject{Status: 429, Code: "too_many_failures", RetryAfter: until.Sub(now),
		Message: lang.NewMsg("err.token.too_many", "time", until.Local().Format("15:04"))}
}

// failedToken counts an invalid key per address. Only triggering the lockout
// goes into the audit log, not every attempt.
func failedToken(tx store.AccountTx, f *model.LoginFailure, remote string, now time.Time) (*TokenReject, error) {
	if f == nil || !f.LockedUntil.IsZero() || now.Sub(f.LastAt) >= TokenLockDuration {
		f = &model.LoginFailure{Username: TokenFailureName, Remote: remote}
	}
	f.Count++
	f.LastAt = now
	rej := &TokenReject{Status: 401, Code: "token_invalid", Message: lang.NewMsg(MsgBadToken)}
	if f.Count >= TokenMaxFailures {
		f.LockedUntil = now.Add(TokenLockDuration)
		rej = lockedReject(f.LockedUntil, now)
		oplog.AddressLocked.Log("remote", remote, "count", f.Count, "until", f.LockedUntil.Local().Format("15:04"))
		if err := tx.AddAudit(AuditEntry(now, "", "token_failures", "", lang.NewMsg("audit.token_failures", "count", f.Count,
			"remote", remote, "time", f.LockedUntil.Local().Format("15:04")), remote)); err != nil {
			return nil, err
		}
	}
	return rej, tx.PutLoginFailure(f)
}

// TokenAllowed returns the rights of a key role. typ is the element type a
// delivery key wants to write ("" if none). The binding to the source is
// checked by the caller, because the source never comes from the request.
func TokenAllowed(k *model.APIToken, a Action, typ string) bool {
	if k == nil {
		return false
	}
	switch a {
	case ActAPIRead:
		return k.Role == model.TokenRead || k.Role == model.TokenDeliver
	case ActAPIDeliver:
		if k.Role != model.TokenDeliver || k.Source == "" {
			return false
		}
		return typ == "" || len(k.Types) == 0 || slices.Contains(k.Types, typ)
	}
	return false
}
