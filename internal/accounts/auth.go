// Package accounts handles login, rights, accounts, service accounts, access
// keys and the audit log, without HTTP. It sits in the layer accounts, above
// lang, model, store and analysis and below importer, maintenance and server.
package accounts

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/oplog"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// ---------------------------------------------------------------------------
// Login and rights: password hash, password rules,
// login with lockout per username and address, sessions,
// setup code, rights check. No HTTP; the endpoints are in package server.
// All functions work in one transaction (Tx) and write to the
// audit log.
// ---------------------------------------------------------------------------

const (
	AuthLocal = "local" // User.AuthSource for accounts with a password

	minPasswordLen = 12  // characters
	maxPasswordLen = 256 // characters, protection against very long input

	maxFailures  = 5                // failed attempts in a row per name and address
	lockDuration = 15 * time.Minute // lockout after that

	sessionIdle  = 12 * time.Hour     // without access
	SessionMax   = 7 * 24 * time.Hour // at the latest
	sessionTouch = time.Minute        // write "last used" at most this often
)

// PBKDF2Iterations is the number of iterations for new hashes (OWASP
// recommendation for PBKDF2-HMAC-SHA-256). Only for tests and checks: only
// test files lower the value so that tests stay fast; the program has no
// switch and no start option for it.
var PBKDF2Iterations = 600_000

const hashScheme = "pbkdf2-sha256"

// HashPassword computes the stored hash:
// pbkdf2-sha256$<iterations>$<salt>$<hash>, salt and hash in Base64.
func HashPassword(pw string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	return hashWith(pw, salt, PBKDF2Iterations)
}

func hashWith(pw string, salt []byte, iter int) (string, error) {
	key, err := pbkdf2.Key(sha256.New, pw, salt, iter, 32)
	if err != nil {
		return "", err
	}
	enc := base64.RawStdEncoding
	return fmt.Sprintf("%s$%d$%s$%s", hashScheme, iter, enc.EncodeToString(salt), enc.EncodeToString(key)), nil
}

// checkPassword compares in constant time. rehash reports that the hash was
// computed with fewer iterations than usual today and should be recomputed
// on a successful login.
func checkPassword(encoded, pw string) (ok, rehash bool) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != hashScheme {
		return false, false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < 1 {
		return false, false
	}
	enc := base64.RawStdEncoding
	salt, err1 := enc.DecodeString(parts[2])
	want, err2 := enc.DecodeString(parts[3])
	if err1 != nil || err2 != nil {
		return false, false
	}
	got, err := pbkdf2.Key(sha256.New, pw, salt, iter, len(want))
	if err != nil {
		return false, false
	}
	ok = subtle.ConstantTimeCompare(got, want) == 1
	return ok, ok && iter < PBKDF2Iterations
}

// dummyHash is the hash of a random password. It is checked even for an
// unknown name so that the response time does not reveal whether the name exists.
var dummyHash = sync.OnceValue(func() string {
	h, _ := HashPassword(newToken())
	return h
})

// commonPasswords lists very common passwords with at least 12 characters
// (lower case). Kept short on purpose; a complete list would be a
// separate extension.
var commonPasswords = map[string]bool{
	"123456789012": true, "1234567890123": true, "12345678901234": true,
	"passwort1234": true, "password1234": true, "passwort123!": true, "password123!": true,
	"qwertzuiop12": true, "qwertyuiop12": true, "qwertzuiopü": true, "qwertyuiopas": true,
	"aaaaaaaaaaaa": true, "abcdefghijkl": true, "abc123456789": true,
	"hallo1234567": true, "willkommen12": true, "willkommen123": true, "willkommen1234": true,
	"sommer2026!!": true, "winter2026!!": true, "geheim123456": true, "administrator": true,
}

// ValidatePassword checks the password rules: 12 to 256 characters, not the
// username, not in the list of common passwords. No special characters
// required.
func ValidatePassword(username, pw string) error {
	n := utf8.RuneCountInString(pw)
	lower, user := strings.ToLower(pw), strings.ToLower(username)
	// "almost the username": contains it and has fewer than 6 more characters
	nearName := user != "" && strings.Contains(lower, user) && n-utf8.RuneCountInString(user) < 6
	switch {
	case n < minPasswordLen:
		return model.Reject("password", "err.password.too_short", "n", minPasswordLen)
	case n > maxPasswordLen:
		return model.Reject("password", "err.password.too_long", "n", maxPasswordLen)
	case nearName:
		return model.Reject("password", "err.password.like_username")
	case commonPasswords[lower]:
		return model.Reject("password", "err.password.common")
	}
	return nil
}

// NormalizeUsername checks a username when an account is created: no white
// space at the edges, lower case, 2 to 64 characters, only a–z, ä, ö, ü, ß,
// 0–9 and . _ - @. This rules out names that look the same but differ (for
// example with a Cyrillic „а“). Login does not check this, so that existing
// names stay valid.
func NormalizeUsername(name string) (string, error) {
	n := strings.ToLower(strings.TrimSpace(name))
	if l := utf8.RuneCountInString(n); l < 2 || l > 64 {
		return "", model.Reject("username", "err.username.length")
	}
	for _, r := range n {
		if !usernameRune(r) {
			shown := lang.NewMsg("err.username.char", "c", string(r))
			if unicode.IsSpace(r) {
				shown = lang.NewMsg("err.username.char_space")
			} else if !unicode.IsPrint(r) || r > 0x7f {
				shown = lang.NewMsg("err.username.char_code", "c", string(r), "code", fmt.Sprintf("U+%04X", r))
			}
			return "", model.Reject("username", "err.username.chars", "char", shown)
		}
	}
	return n, nil
}

func usernameRune(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || strings.ContainsRune("äöüß._-@", r)
}

func validRole(role string) bool {
	return role == model.RoleReader || role == model.RoleArchitect || role == model.RoleAdmin || role == model.RoleMaintainer
}

// RoleLabel is the name of the role in the language lng (role.label.<role>).
func RoleLabel(lng, role string) string { return RoleArg(role).In(lng) }

// RoleArg returns the name of the role as a message value.
func RoleArg(role string) lang.Arg {
	switch role {
	case model.RoleReader, model.RoleArchitect, model.RoleAdmin, model.RoleMaintainer:
		return lang.ArgOf(lang.NewMsg("role.label." + role))
	}
	return lang.Arg{V: role}
}

// newToken returns 32 random bytes, URL-safe (session key, start password).
func newToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// TokenHash returns the form in which a session key is stored in the database.
func TokenHash(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// NewSetupCode returns the setup code for the first administrator: eight
// digits in two groups, to be typed in from the terminal.
func NewSetupCode() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	d := make([]byte, 8)
	for i := range b {
		d[i] = '0' + b[i]%10 // slight non-uniformity does not matter here
	}
	return string(d[:4]) + "-" + string(d[4:])
}

// sameSetupCode compares in constant time; spaces and hyphens do not count.
func sameSetupCode(want, given string) bool {
	clean := func(s string) []byte {
		return []byte(strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(s)))
	}
	w, g := clean(want), clean(given)
	return len(w) > 0 && subtle.ConstantTimeCompare(w, g) == 1
}

// ---------------------------------------------------------------------------
// Accounts
// ---------------------------------------------------------------------------

// NewUser holds the data for creating an account.
type NewUser struct {
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Role        string `json:"role"`
	Password    string `json:"password"`
	// MustChangePassword is set only by the server (start password)
	MustChangePassword bool `json:"-"`
	// MultiTenant is set by the server in multi-tenant mode: then Role is
	// a role on the account, SystemRoleNone or admin (storedSystemRole)
	MultiTenant bool `json:"-"`
}

// CreateUser checks the data and creates a local account.
func CreateUser(tx store.AccountTx, in NewUser, now time.Time) (*model.User, error) {
	return createUser(tx, in, "", now)
}

// createUser creates the account; hash is the hash of in.Password computed
// beforehand (bulk creation hashes outside the transaction), empty means
// compute it here.
func createUser(tx store.AccountTx, in NewUser, hash string, now time.Time) (*model.User, error) {
	name, err := NormalizeUsername(in.Username)
	if err != nil {
		return nil, err
	}
	if !validRole(in.Role) {
		return nil, model.Reject("role", "err.role.unknown", "role", in.Role)
	}
	if err := ValidatePassword(name, in.Password); err != nil {
		return nil, err
	}
	if u, err := tx.UserByName(name); err != nil {
		return nil, err
	} else if u != nil {
		return nil, model.Reject("username", "err.username.taken", "name", name)
	}
	display := strings.TrimSpace(in.DisplayName)
	if display == "" {
		display = name
	}
	h := hash
	if h == "" {
		if h, err = HashPassword(in.Password); err != nil {
			return nil, err
		}
	}
	u := &model.User{ID: store.NewUUID(), Username: name, DisplayName: display, Role: in.Role, PasswordHash: h,
		Active: true, AuthSource: AuthLocal, CreatedAt: now, MustChangePassword: in.MustChangePassword}
	return u, tx.PutUser(u)
}

// SetupFirstAdmin creates the first administrator. This works only while there
// is no account, and only with the setup code from the terminal.
func SetupFirstAdmin(tx store.AccountTx, wantCode, givenCode string, in NewUser, remote string, now time.Time) (*model.User, error) {
	n, err := tx.UserCount()
	if err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, model.Reject("", "err.setup.done")
	}
	if !sameSetupCode(wantCode, givenCode) {
		return nil, model.Reject("code", "err.setup.code_wrong")
	}
	in.Role = model.RoleAdmin
	u, err := CreateUser(tx, in, now)
	if err != nil {
		return nil, err
	}
	return u, tx.AddAudit(AuditEntry(now, u.ID, "setup", u.Username, lang.NewMsg("audit.setup"), remote))
}

// ---------------------------------------------------------------------------
// Login, sessions, logout
// ---------------------------------------------------------------------------

// LoginResult is the result of a login attempt. A failed attempt is not an
// error in the sense of error, because counters and audit log must be
// stored (the transaction must not be rolled back).
type LoginResult struct {
	User        *model.User
	Token       string    // session key for the cookie
	Message     lang.Msg  // on failure: message for display
	LockedUntil time.Time // set if this pair of name and address is locked
}

// OK reports whether the login succeeded.
func (r LoginResult) OK() bool { return r.User != nil }

const MsgBadLogin = "err.login.wrong"

// Login checks username and password. Failed attempts count per pair of
// username and sender address: after maxFailures in a row the pair is locked
// for lockDuration; other addresses are not affected.
func Login(tx store.AccountTx, username, password, remote string, now time.Time) (LoginResult, error) {
	name := strings.ToLower(strings.TrimSpace(username))
	if utf8.RuneCountInString(name) > 64 {
		name = string([]rune(name)[:64])
	}
	u, err := tx.UserByName(name)
	if err != nil {
		return LoginResult{}, err
	}
	// Failed attempts with an unknown name count under a hash of the name:
	// often it is a password typed into the wrong field, which then does not
	// end up in the database in plain text.
	if u != nil && u.Kind == model.KindService {
		u = nil // service accounts never log in; counts like an unknown name
	}
	key := name
	if u == nil {
		key = unknownNameKey(name)
	}
	f, err := tx.LoginFailure(key, remote)
	if err != nil {
		return LoginResult{}, err
	}
	if f != nil && f.LockedUntil.After(now) {
		return LoginResult{Message: lockedMessage(f.LockedUntil), LockedUntil: f.LockedUntil}, nil
	}
	hash := dummyHash()
	if u != nil && u.AuthSource == AuthLocal {
		hash = u.PasswordHash
	}
	ok, rehash := checkPassword(hash, password)
	if !ok || u == nil || u.AuthSource != AuthLocal {
		return failedLogin(tx, f, key, u, remote, now)
	}
	if !u.Active {
		if err := tx.AddAudit(AuditEntry(now, u.ID, "login_failed", name, lang.NewMsg("audit.login_failed.locked"), remote)); err != nil {
			return LoginResult{}, err
		}
		return LoginResult{Message: lang.NewMsg("err.login.locked_account")}, nil
	}
	if f != nil {
		if err := tx.DeleteLoginFailure(key, remote); err != nil {
			return LoginResult{}, err
		}
	}
	if rehash {
		if u.PasswordHash, err = HashPassword(password); err != nil {
			return LoginResult{}, err
		}
	}
	u.LastLoginAt = now
	if err := tx.PutUser(u); err != nil {
		return LoginResult{}, err
	}
	if err := tx.DeleteExpiredSessions(now, now.Add(-sessionIdle)); err != nil {
		return LoginResult{}, err
	}
	token, err := NewSession(tx, u.ID, now)
	if err != nil {
		return LoginResult{}, err
	}
	if err := tx.AddAudit(model.AuditEntry{Time: now, UserID: u.ID, Action: "login", Object: name, Remote: remote}); err != nil {
		return LoginResult{}, err
	}
	return LoginResult{User: u, Token: token}, nil
}

// failedLogin counts a failed attempt. The name goes into the audit log only
// if the account exists: an unknown "name" is often a password typed into
// the wrong field by mistake.
// unknownNameKey is the key for failed attempts with a name that has no
// account ("?" and SHA-256 of the name, never a valid username).
func unknownNameKey(name string) string { return "?" + TokenHash(name) }

func failedLogin(tx store.AccountTx, f *model.LoginFailure, name string, u *model.User, remote string, now time.Time) (LoginResult, error) {
	f, detail, err := countFailure(tx, f, name, remote, now)
	if err != nil {
		return LoginResult{}, err
	}
	res := LoginResult{Message: lang.NewMsg(MsgBadLogin)}
	if !f.LockedUntil.IsZero() {
		res = LoginResult{Message: lockedMessage(f.LockedUntil), LockedUntil: f.LockedUntil}
	}
	e := AuditEntry(now, "", "login_failed", "", lang.NewMsg("audit.login_failed.unknown", "attempt", detail), remote)
	if u != nil {
		e = AuditEntry(now, u.ID, "login_failed", u.Username, lang.NewMsg("audit.login_failed.wrong", "attempt", detail), remote)
	}
	if err := tx.AddAudit(e); err != nil {
		return LoginResult{}, err
	}
	return res, nil
}

// countFailure counts a failed attempt for name at remote and locks both
// for lockDuration after maxFailures in a row (sign-in and the
// confirmation of a start password share this rule and this counter). It
// returns the stored count and the detail for the audit log.
func countFailure(tx store.AccountTx, f *model.LoginFailure, name, remote string, now time.Time) (*model.LoginFailure, lang.Msg, error) {
	// count afresh: first attempt, lockout expired or last failed attempt
	// longer ago than the lockout duration
	if f == nil || !f.LockedUntil.IsZero() || now.Sub(f.LastAt) >= lockDuration {
		f = &model.LoginFailure{Username: name, Remote: remote}
	}
	f.Count++
	f.LastAt = now
	detail := lang.NewMsg("audit.login_failed.attempt", "count", f.Count)
	if f.Count >= maxFailures {
		f.LockedUntil = now.Add(lockDuration)
		detail = lang.NewMsg("audit.login_failed.attempt_locked", "count", f.Count, "time", f.LockedUntil.Format("15:04"))
		oplog.LoginLocked.Log("remote", f.Remote, "count", f.Count, "until", f.LockedUntil.Local().Format("15:04")) // never the name
	}
	return f, detail, tx.PutLoginFailure(f)
}

func lockedMessage(until time.Time) lang.Msg {
	return lang.NewMsg("err.login.too_many", "time", until.Local().Format("15:04"))
}

// NewSession creates a session and returns its key. The database stores
// only its hash.
func NewSession(tx store.AccountTx, userID string, now time.Time) (string, error) {
	token := newToken()
	return token, tx.PutSession(&model.Session{IDHash: TokenHash(token), UserID: userID,
		CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(SessionMax)})
}

// SessionUser returns the account for a session key, or nil if the session
// is unknown, expired (12 hours without access, 7 days in total) or the
// account is locked. Expired sessions are deleted; on access "last used" is
// written at most once per minute. It therefore needs a writing transaction.
func SessionUser(tx store.AccountTx, token string, now time.Time) (*model.User, error) {
	u, _, err := SessionOf(tx, token, now)
	return u, err
}

// SessionOf is SessionUser with the session itself (its active tenant in
// multi-tenant mode); both nil if there is no valid session.
func SessionOf(tx store.AccountTx, token string, now time.Time) (*model.User, *model.Session, error) {
	if token == "" {
		return nil, nil, nil
	}
	h := TokenHash(token)
	s, err := tx.Session(h)
	if err != nil || s == nil {
		return nil, nil, err
	}
	if !s.ExpiresAt.After(now) || now.Sub(s.LastSeenAt) >= sessionIdle {
		return nil, nil, tx.DeleteSession(h)
	}
	u, err := tx.User(s.UserID)
	if err != nil {
		return nil, nil, err
	}
	if u == nil || !u.Active || u.Kind == model.KindService {
		return nil, nil, tx.DeleteUserSessions(s.UserID)
	}
	if now.Sub(s.LastSeenAt) >= sessionTouch {
		s.LastSeenAt = now
		if err := tx.PutSession(s); err != nil {
			return nil, nil, err
		}
	}
	return u, s, nil
}

// Logout ends the session at once.
func Logout(tx store.AccountTx, token, remote string, now time.Time) error {
	h := TokenHash(token)
	s, err := tx.Session(h)
	if err != nil || s == nil {
		return err
	}
	if err := tx.DeleteSession(h); err != nil {
		return err
	}
	u, err := tx.User(s.UserID)
	if err != nil {
		return err
	}
	name := ""
	if u != nil {
		name = u.Username
	}
	return tx.AddAudit(model.AuditEntry{Time: now, UserID: s.UserID, Action: "logout", Object: name, Remote: remote})
}

// ChangeOwnPassword changes the own password; the old password is required.
// It ends all other sessions of the account; the current one (keepToken) stays.
func ChangeOwnPassword(tx store.AccountTx, u *model.User, oldPw, newPw, keepToken, remote string, now time.Time) error {
	if ok, _ := checkPassword(u.PasswordHash, oldPw); !ok {
		return model.Reject("oldPassword", "err.password.old_wrong")
	}
	if newPw == oldPw {
		return model.Reject("newPassword", "err.password.same")
	}
	if err := ValidatePassword(u.Username, newPw); err != nil {
		return err
	}
	h, err := HashPassword(newPw)
	if err != nil {
		return err
	}
	var detail lang.Msg
	if u.MustChangePassword {
		detail = lang.NewMsg("audit.password_changed.from_start")
	}
	u.PasswordHash, u.MustChangePassword = h, false
	if err := tx.PutUser(u); err != nil {
		return err
	}
	keep, err := tx.Session(TokenHash(keepToken))
	if err != nil {
		return err
	}
	if err := tx.DeleteUserSessions(u.ID); err != nil {
		return err
	}
	if keep != nil && keep.UserID == u.ID {
		if err := tx.PutSession(keep); err != nil {
			return err
		}
	}
	return tx.AddAudit(AuditEntry(now, u.ID, "password_changed", u.Username, detail, remote))
}

// ---------------------------------------------------------------------------
// Rights
// ---------------------------------------------------------------------------

// Action is a function that needs a right.
type Action string

const (
	ActView           Action = "view"               // views, gaps, graph, target state
	ActOwnPassword    Action = "own_password"       // logout, own password
	ActEditElement    Action = "element_edit"       // change/discard field, create/delete relation, suggest key
	ActCreateElement  Action = "element_create"     //
	ActDeleteElement  Action = "element_delete"     //
	ActImport         Action = "import"             // upload, preview, mapping, apply
	ActNewSourcePrio  Action = "priority_new"       // priority of a new source on import
	ActSetPriority    Action = "priority_change"    // existing priorities, also "manual"
	ActBackup         Action = "backup"             //
	ActExport         Action = "export"             // Excel export of the own tenant
	ActReset          Action = "reset_all"          //
	ActManageUsers    Action = "accounts_manage"    //
	ActViewAudit      Action = "audit_view"         //
	ActViewServerInfo Action = "data_file_view"     // field dataFile in /api/state
	ActAPIRead        Action = "api_read"           // reading endpoints under /api/v1
	ActAPIDeliver     Action = "api_deliver"        // writing endpoints under /api/v1, delivery keys only
	ActSetMaintainers Action = "maintainers_change" // set ‘Maintaining accounts’ of an element
	ActEditPlans      Action = "plan_edit"          // create, change, delete plan states
	ActDecide         Action = "portfolio_decide"   // set, change, empty, discard the portfolio decision
)

var Rights = map[Action][]string{
	ActView:           {model.RoleReader, model.RoleArchitect, model.RoleAdmin, model.RoleMaintainer},
	ActOwnPassword:    {model.RoleReader, model.RoleArchitect, model.RoleAdmin, model.RoleMaintainer},
	ActEditElement:    {model.RoleArchitect, model.RoleAdmin},
	ActCreateElement:  {model.RoleArchitect, model.RoleAdmin},
	ActDeleteElement:  {model.RoleArchitect, model.RoleAdmin},
	ActImport:         {model.RoleArchitect, model.RoleAdmin},
	ActNewSourcePrio:  {model.RoleArchitect, model.RoleAdmin},
	ActSetPriority:    {model.RoleAdmin},
	ActBackup:         {model.RoleArchitect, model.RoleAdmin},
	ActExport:         {model.RoleReader, model.RoleArchitect, model.RoleAdmin, model.RoleMaintainer}, // whoever may read the tenant
	ActReset:          {model.RoleAdmin},
	ActManageUsers:    {model.RoleAdmin},
	ActViewAudit:      {model.RoleAdmin},
	ActViewServerInfo: {model.RoleAdmin},
	ActAPIRead:        {model.RoleReader, model.RoleArchitect, model.RoleAdmin, model.RoleMaintainer},
	ActAPIDeliver:     {}, // persons write via /api/v1 only once the UI moves there
	ActSetMaintainers: {model.RoleArchitect, model.RoleAdmin},
	ActEditPlans:      {model.RoleArchitect, model.RoleAdmin}, // not the maintainer: a plan state holds for everyone
	ActDecide:         {model.RoleAdmin},                      // assessing is element_edit, deciding is not
}

// fieldRights names the fields that need a right of their own on top of the
// right to edit the element.
var fieldRights = map[string]Action{model.AttrPortfolioDecision: ActDecide}

// FieldRight returns the right a field needs on top of the right to edit
// the element; empty for ordinary fields. A delivery key never has such a
// right, so /api/v1 never writes or withdraws these fields.
func FieldRight(attr string) Action { return fieldRights[attr] }

// MaySetField reports whether the account may set the field, given that it
// may edit the element.
func MaySetField(u *model.User, attr string) bool {
	r := FieldRight(attr)
	return r == "" || Allowed(u, r, nil)
}

// Allowed decides by role whether the account may perform the action.
// el is not evaluated: what a maintainer may do only on own elements
// (condRights) is checked by allowedRoute, editAllowed and relationAllowed in
// maintainers.go.
// Locked or missing accounts may do nothing, nor may service accounts:
// they act only through their keys (tokenAllowed).
func Allowed(u *model.User, a Action, el *model.Element) bool {
	_ = el
	if u == nil || !u.Active || u.Kind == model.KindService {
		return false
	}
	return slices.Contains(Rights[a], u.Role)
}

// ---------------------------------------------------------------------------
// Account management for administrators
// ---------------------------------------------------------------------------

// AdminCreateUser creates an account with a random start password and
// returns it once. The account then changes it itself.
func AdminCreateUser(tx store.AccountTx, admin *model.User, in NewUser, remote string, now time.Time) (*model.User, string, error) {
	roleArg := RoleArg
	if in.MultiTenant {
		var err error
		if in.Role, err = storedSystemRole(in.Role); err != nil {
			return nil, "", err
		}
		roleArg = SystemRoleArg
	}
	in.Password = ReadablePassword()
	in.MustChangePassword = true // Choose an own password first
	u, err := CreateUser(tx, in, now)
	if err != nil {
		return nil, "", err
	}
	return u, in.Password, tx.AddAudit(AuditEntry(now, admin.ID, "account_created", u.Username,
		lang.NewMsg("audit.account_created", "role", roleArg(u.Role)), remote))
}

// UserChange holds changes to an account; nil means unchanged.
type UserChange struct {
	ID            string  `json:"id"`
	DisplayName   *string `json:"displayName"`
	Role          *string `json:"role"`
	Active        *bool   `json:"active"`
	ResetPassword bool    `json:"resetPassword"`
	// AdminPassword is the own password of the administrator; in multi-tenant
	// mode a new start password needs it
	AdminPassword string `json:"adminPassword"`
	// Confirmed is set by the server after ConfirmOwnPassword accepted
	// AdminPassword (in its own transaction, so that a failed attempt is
	// stored); without it a new start password in multi-tenant mode is refused
	Confirmed bool `json:"-"`
	// MultiTenant is set by the server in multi-tenant mode: Role is then
	// SystemRoleNone or admin (storedSystemRole), and a new start password
	// needs AdminPassword and leaves a note for the person
	MultiTenant bool `json:"-"`
}

// AdminUpdateUser changes display name, role or lockout, or sets a new start
// password (returned, otherwise empty). Role and lockout of the own account
// can only be changed by another administrator, and at least one active
// administrator always remains. Role change, lockout and new password end all
// sessions of the account.
func AdminUpdateUser(tx store.AccountTx, admin *model.User, ch UserChange, remote string, now time.Time) (string, error) {
	u, err := tx.User(ch.ID)
	if err != nil {
		return "", err
	}
	if u == nil {
		return "", model.Reject("", "err.account.unknown")
	}
	if u.Kind == model.KindService {
		return "", model.Reject("", "err.account.is_service")
	}
	if ch.MultiTenant && ch.ResetPassword && !ch.Confirmed {
		return "", model.Reject("adminPassword", "err.account.confirm_password_missing")
	}
	var details []lang.Msg
	endSessions := false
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
	roleArg := RoleArg
	if ch.MultiTenant && ch.Role != nil {
		roleArg = SystemRoleArg
		if *ch.Role == SystemRoleNone && SystemRoleOf(u.Role) == SystemRoleNone {
			ch.Role = nil // already without a system right, whatever is stored
		} else if r, err := storedSystemRole(*ch.Role); err != nil {
			return "", err
		} else {
			ch.Role = &r
		}
	}
	if ch.Role != nil && *ch.Role != u.Role {
		if !validRole(*ch.Role) {
			return "", model.Reject("role", "err.role.unknown", "role", *ch.Role)
		}
		if u.ID == admin.ID {
			return "", model.Reject("role", "err.account.own_role")
		}
		details = append(details, lang.NewMsg("audit.change.role", "before", roleArg(u.Role), "after", roleArg(*ch.Role)))
		u.Role = *ch.Role
		endSessions = true
	}
	if ch.Active != nil && *ch.Active != u.Active {
		if u.ID == admin.ID {
			return "", model.Reject("active", "err.account.own_lock")
		}
		if *ch.Active {
			details = append(details, lang.NewMsg("audit.change.unlocked"))
		} else {
			details = append(details, lang.NewMsg("audit.change.locked"))
			endSessions = true
		}
		u.Active = *ch.Active
	}
	pw := ""
	if ch.ResetPassword {
		pw = ReadablePassword()
		if u.PasswordHash, err = HashPassword(pw); err != nil {
			return "", err
		}
		u.MustChangePassword = true
		if ch.MultiTenant {
			u.PasswordResetAt = now.UTC() // note after the next sign-in
		}
		details = append(details, lang.NewMsg("audit.change.new_start_password"))
		endSessions = true
	}
	if len(details) == 0 {
		return "", nil
	}
	if err := tx.PutUser(u); err != nil {
		return "", err
	}
	if n, err := activeAdmins(tx); err != nil {
		return "", err
	} else if n == 0 {
		return "", model.Reject("", "err.account.last_admin")
	}
	if endSessions {
		if err := tx.DeleteUserSessions(u.ID); err != nil {
			return "", err
		}
	}
	if ch.ResetPassword {
		if err := tx.ClearLoginFailures(u.Username); err != nil {
			return "", err
		}
	}
	return pw, tx.AddAudit(AuditEntry(now, admin.ID, "account_changed", u.Username, AuditDetails(details), remote))
}

// ConfirmOwnPassword checks the own password of the administrator before a new
// start password in multi-tenant mode: there the administrator of the program
// could otherwise take over any account and with it its tenants. A wrong
// password counts as a failed attempt under the name and address of the
// administrator, like a failed sign-in, and shares its counter: after
// maxFailures in a row confirming and signing in from this address with this
// name are blocked for lockDuration. The session that is open stays valid, and
// -unlock lifts the lock, so the only administrator cannot lock themselves out
// for good. As with Login, a failure is no error, so that the count is stored:
// reject is the answer to show (at the field adminPassword), err only a fault
// of the store. action names the step being confirmed (one of the Confirm…
// constants); the entry in the system log names it.
func ConfirmOwnPassword(tx store.AccountTx, admin *model.User, pw, action, remote string, now time.Time) (reject error, err error) {
	if pw == "" {
		return model.Reject("adminPassword", "err.account.confirm_password_missing"), nil
	}
	me, err := tx.User(admin.ID)
	if err != nil {
		return nil, err
	}
	if me == nil {
		return model.Reject("adminPassword", "err.account.confirm_password_wrong"), nil
	}
	f, err := tx.LoginFailure(me.Username, remote)
	if err != nil {
		return nil, err
	}
	if f != nil && f.LockedUntil.After(now) {
		return model.Reject("adminPassword", "err.account.confirm_locked", "time", f.LockedUntil.Local().Format("15:04")), nil
	}
	if ok, _ := checkPassword(me.PasswordHash, pw); ok {
		if f != nil {
			return nil, tx.DeleteLoginFailure(me.Username, remote)
		}
		return nil, nil
	}
	f, detail, err := countFailure(tx, f, me.Username, remote, now)
	if err != nil {
		return nil, err
	}
	if err := tx.AddAudit(AuditEntry(now, me.ID, "confirm_failed", me.Username, confirmFailedMsg(action, detail), remote)); err != nil {
		return nil, err
	}
	if !f.LockedUntil.IsZero() {
		return model.Reject("adminPassword", "err.account.confirm_locked", "time", f.LockedUntil.Local().Format("15:04")), nil
	}
	return model.Reject("adminPassword", "err.account.confirm_password_wrong"), nil
}

// The steps that ask for the own password of the system administrator
// (ConfirmOwnPassword); each has its own text in the system log.
const (
	ConfirmStartPassword = "start_password"
	ConfirmBulk          = "bulk"
	ConfirmReset         = "reset"
	ConfirmArchive       = "archive"
	ConfirmReactivate    = "reactivate"
	ConfirmDelete        = "delete"
	ConfirmRestore       = "restore"
)

// confirmFailedMsg is the text of a failed confirmation of action; the
// keys are written out so that the check of unused texts finds them. An
// unknown action gets the neutral text (also used by older entries).
func confirmFailedMsg(action string, attempt lang.Msg) lang.Msg {
	switch action {
	case ConfirmStartPassword:
		return lang.NewMsg("audit.confirm_failed.start_password", "attempt", attempt)
	case ConfirmBulk:
		return lang.NewMsg("audit.confirm_failed.bulk", "attempt", attempt)
	case ConfirmReset:
		return lang.NewMsg("audit.confirm_failed.reset", "attempt", attempt)
	case ConfirmArchive:
		return lang.NewMsg("audit.confirm_failed.archive", "attempt", attempt)
	case ConfirmReactivate:
		return lang.NewMsg("audit.confirm_failed.reactivate", "attempt", attempt)
	case ConfirmDelete:
		return lang.NewMsg("audit.confirm_failed.delete", "attempt", attempt)
	case ConfirmRestore:
		return lang.NewMsg("audit.confirm_failed.restore", "attempt", attempt)
	}
	return lang.NewMsg("audit.confirm_failed.wrong", "attempt", attempt)
}

// ConfirmResetNote removes the note about a start password set by the
// administration of the program: the person has read it.
func ConfirmResetNote(tx store.AccountTx, userID string) error {
	u, err := tx.User(userID)
	if err != nil || u == nil || u.PasswordResetAt.IsZero() {
		return err
	}
	u.PasswordResetAt = time.Time{}
	return tx.PutUser(u)
}

func activeAdmins(tx store.AccountTx) (int, error) {
	us, err := tx.Users()
	if err != nil {
		return 0, err
	}
	n := 0
	for _, u := range us {
		if u.Active && u.Role == model.RoleAdmin {
			n++
		}
	}
	return n, nil
}

// ReadablePassword returns a start password of 16 easily readable characters
// in four groups (without 0/O, 1/l/I), about 92 bits of randomness.
func ReadablePassword() string {
	const alphabet = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	var sb strings.Builder
	for i := 0; i < 16; i++ {
		if i > 0 && i%4 == 0 {
			sb.WriteByte('-')
		}
		n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		sb.WriteByte(alphabet[n.Int64()])
	}
	return sb.String()
}

// SetOwnLanguage sets the language of the own account; empty = no choice.
func SetOwnLanguage(tx store.AccountTx, userID, lng string) error {
	if lng != "" && !lang.Known(lng) {
		return model.Reject("language", "err.account.language_unknown", "language", lng)
	}
	u, err := tx.User(userID)
	if err != nil {
		return err
	}
	if u == nil {
		return model.Reject("language", "err.account.unknown")
	}
	u.Language = lng
	return tx.PutUser(u)
}
