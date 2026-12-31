package maintenance

// Maintainers and ‘Maintaining accounts’: who may edit which element.
//
// A maintainer reads like a reader and changes only own elements: those where
// the account is listed under ‘Maintaining accounts’, and their sub-elements
// of the same type via ‘is part of’. Relations only if the From end is an own
// element, never ‘affects’ and ‘serves’. Only architect and administrator set
// the entries. An entry takes effect only with the role maintainer. The only
// calculation for this is effectiveMaintainers.

import (
	"slices"
	"sort"
	"strings"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// ForbiddenError means the role allows the action in principle, but not on
// this element (403 in the server).
type ForbiddenError struct{ M lang.Msg }

// Error returns the message in the default language.
func (e *ForbiddenError) Error() string { return e.M.In(lang.Default) }

// Message returns the message for display in any language.
func (e *ForbiddenError) Message() lang.Msg { return e.M }

func forbid(key string, kv ...any) error {
	return &ForbiddenError{M: lang.NewMsg(key, kv...)}
}

// condRights lists actions a role may perform only on certain elements. The
// server lets the request through for them (AllowedRoute); the check per
// element is done by editAllowed and relationAllowed in the transaction.
var condRights = map[accounts.Action][]string{
	accounts.ActEditElement: {model.RoleMaintainer},
}

// AllowedRoute reports whether the account may call the endpoint in
// principle, and whether with or without a check per element.
func AllowedRoute(u *model.User, a accounts.Action) bool {
	if accounts.Allowed(u, a, nil) {
		return true
	}
	return u != nil && u.Active && u.Kind != model.KindService && slices.Contains(condRights[a], u.Role)
}

// RelTypesNever lists relation types a maintainer never creates or deletes;
// they change target state, roadmap and gaps of other elements.
var RelTypesNever = []string{model.RelAffects, model.RelServes}

// Entry is an effective ‘Maintaining accounts’ entry on an element.
// Via empty: entered directly; otherwise the key of the parent element
// from which the entry is inherited.
type Entry struct {
	UserID string `json:"userId"`
	Via    string `json:"via,omitempty"`
}

// effectiveMaintainers returns per element the accounts from ‘Maintaining
// accounts’, direct and inherited (downwards via ‘is part of’, same type only,
// safe against cycles). A direct entry takes precedence over an inherited one;
// with several paths the shortest applies, with equal length the smaller key.
// Only entries of the kind "account" (MaintUnit is only prepared).
func effectiveMaintainers(tx store.DataTx) (map[string][]Entry, error) {
	ms, err := tx.Maintainers()
	if err != nil {
		return nil, err
	}
	out := map[string][]Entry{}
	if len(ms) == 0 {
		return out, nil
	}
	els, err := tx.Elements()
	if err != nil {
		return nil, err
	}
	rels, err := tx.Relations()
	if err != nil {
		return nil, err
	}
	typeOf := map[string]string{}
	for _, e := range els {
		typeOf[e.Key] = e.Type
	}
	children := map[string][]string{}
	for _, r := range rels {
		if r.Type == model.RelPartOf && r.From != r.To && typeOf[r.From] != "" && typeOf[r.From] == typeOf[r.To] {
			children[r.To] = append(children[r.To], r.From)
		}
	}
	for _, c := range children {
		sort.Strings(c)
	}
	// per account breadth-first search from its direct elements
	direct := map[string][]string{} // account -> keys
	for key, list := range ms {
		for _, m := range list {
			if m.Kind == store.MaintAccount {
				direct[m.Ref] = append(direct[m.Ref], key)
			}
		}
	}
	users := make([]string, 0, len(direct))
	for u := range direct {
		users = append(users, u)
	}
	sort.Strings(users)
	for _, u := range users {
		roots := direct[u]
		sort.Strings(roots)
		via := map[string]string{}
		var queue []string
		for _, k := range roots {
			via[k] = ""
			queue = append(queue, k)
		}
		for len(queue) > 0 {
			k := queue[0]
			queue = queue[1:]
			src := via[k]
			if src == "" {
				src = k
			}
			for _, c := range children[k] {
				if _, seen := via[c]; !seen {
					via[c] = src
					queue = append(queue, c)
				}
			}
		}
		for k, v := range via {
			out[k] = append(out[k], Entry{UserID: u, Via: v})
		}
	}
	return out, nil
}

// maintScope returns the elements the account maintains (key -> Via), only
// for the role maintainer and an active account; otherwise empty.
func maintScope(tx store.DataTx, u *model.User) (map[string]string, error) {
	out := map[string]string{}
	if u == nil || !u.Active || u.Kind == model.KindService || u.Role != model.RoleMaintainer {
		return out, nil
	}
	eff, err := effectiveMaintainers(tx)
	if err != nil {
		return nil, err
	}
	for k, list := range eff {
		for _, m := range list {
			if m.UserID == u.ID {
				out[k] = m.Via
			}
		}
	}
	return out, nil
}

// actorUser returns the account behind the Actor (nil without account).
func actorUser(tx store.DataTx, a accounts.Actor) (*model.User, error) {
	if a.UserID == "" {
		return nil, nil
	}
	return tx.User(a.UserID)
}

// keyArg returns „Name“ (key) as a message value.
func keyArg(tx store.DataTx, key string) lang.Arg {
	if e, _ := tx.Element(key); e != nil {
		if n, _ := accounts.ShownValue(tx, e.Attrs[model.AttrName]); n != "" {
			return lang.ArgOf(lang.NewMsg("fmt.named_key", "name", lang.QuoteArg(n), "key", key))
		}
	}
	return lang.Arg{V: key}
}

// editAllowed reports whether the account may change fields of this element
// or discard manual values. Architect and administrator always, the
// maintainer only on own elements. nil or *ForbiddenError.
func editAllowed(tx store.DataTx, a accounts.Actor, key string) error {
	if a.UserID == "" {
		return nil // internal call without account (tests, program); via HTTP there is always one (withAuth)
	}
	u, err := actorUser(tx, a)
	if err != nil {
		return err
	}
	if accounts.Allowed(u, accounts.ActEditElement, nil) {
		return nil
	}
	if !AllowedRoute(u, accounts.ActEditElement) {
		return forbid("err.right.missing")
	}
	scope, err := maintScope(tx, u)
	if err != nil {
		return err
	}
	if _, ok := scope[key]; !ok {
		return forbid("err.maint.not_yours", "element", keyArg(tx, key))
	}
	return nil
}

// fieldAllowed reports whether the account may set, empty or discard this
// field, on top of editAllowed: the portfolio decision belongs to the
// administrator (accounts.FieldRight). nil or *ForbiddenError.
func fieldAllowed(tx store.DataTx, a accounts.Actor, attr string) error {
	if a.UserID == "" {
		return nil // internal call without account, as in editAllowed
	}
	u, err := actorUser(tx, a)
	if err != nil {
		return err
	}
	if !accounts.MaySetField(u, attr) {
		return forbid("err.field.right_missing", "field", model.AttrArg(attr))
	}
	return nil
}

// relationAllowed reports whether the account may create or delete a relation
// of this type with this From end. Maintainer: only from an own element, never
// ‘affects’ or ‘serves’. This also protects the inheritance: another's element
// cannot be hung under an own one, because ‘is part of’ starts from the child.
func relationAllowed(tx store.DataTx, a accounts.Actor, typ, from string) error {
	if a.UserID == "" {
		return nil // internal call without account (tests, program); via HTTP there is always one (withAuth)
	}
	u, err := actorUser(tx, a)
	if err != nil {
		return err
	}
	if accounts.Allowed(u, accounts.ActEditElement, nil) {
		return nil
	}
	if !AllowedRoute(u, accounts.ActEditElement) {
		return forbid("err.right.missing")
	}
	for _, t := range RelTypesNever {
		if strings.EqualFold(t, typ) {
			return forbid("err.maint.planning_relation", "relation", model.RelArg(t))
		}
	}
	scope, err := maintScope(tx, u)
	if err != nil {
		return err
	}
	if _, ok := scope[from]; !ok {
		return forbid("err.maint.relation_from_foreign", "element", keyArg(tx, from))
	}
	return nil
}

// SetMaintainers replaces the direct ‘Maintaining accounts’ entries of an
// element (architect and administrator only). Persons of any role are allowed,
// no service accounts. Unchanged entries keep time and author. Audit log entry
// "maintainers_changed" with "+ name" and "− name"; no entry without a change.
func SetMaintainers(tx store.DataTx, key string, userIDs []string, a accounts.Actor) error {
	u, err := actorUser(tx, a)
	if err != nil {
		return err
	}
	if !accounts.Allowed(u, accounts.ActSetMaintainers, nil) {
		return forbid("err.maint.set_not_allowed")
	}
	if e, err := tx.Element(key); err != nil {
		return err
	} else if e == nil {
		return model.Reject("key", "err.element.unknown", "key", key)
	}
	all, err := tx.Maintainers()
	if err != nil {
		return err
	}
	old := map[string]store.Maintainer{}
	for _, m := range all[key] {
		old[m.Kind+"\x00"+m.Ref] = m
	}
	var next []store.Maintainer
	var added, removed []string
	seen := map[string]bool{}
	for _, id := range userIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		acc, err := tx.User(id)
		if err != nil {
			return err
		}
		if acc == nil {
			return model.Reject("users", "err.maint.account_unknown", "id", id)
		}
		if acc.Kind == model.KindService {
			return model.Reject("users", "err.maint.service_account", "name", accounts.AccountArg(acc))
		}
		if m, ok := old[store.MaintAccount+"\x00"+id]; ok {
			next = append(next, m)
			continue
		}
		next = append(next, store.Maintainer{Kind: store.MaintAccount, Ref: id, At: a.Now, By: a.UserID})
		added = append(added, accounts.DisplayName(lang.Default, acc))
	}
	for _, m := range all[key] {
		if m.Kind == store.MaintAccount && !seen[m.Ref] {
			name := m.Ref
			if acc, _ := tx.User(m.Ref); acc != nil {
				name = accounts.DisplayName(lang.Default, acc)
			}
			removed = append(removed, name)
		} else if m.Kind != store.MaintAccount {
			next = append(next, m) // prepared kind stays untouched
		}
	}
	if len(added)+len(removed) == 0 {
		return nil
	}
	if err := tx.SetMaintainers(key, next); err != nil {
		return err
	}
	sort.Strings(added)
	sort.Strings(removed)
	var parts []lang.Msg
	for _, n := range added {
		parts = append(parts, lang.NewMsg("audit.maint.added", "name", n))
	}
	for _, n := range removed {
		parts = append(parts, lang.NewMsg("audit.maint.removed", "name", n))
	}
	return a.Log(tx, "maintainers_changed", key, accounts.AuditDetails(parts))
}

// MaintainerView is a ‘Maintaining accounts’ entry for the UI. Effective: the
// account is an active maintainer and the entry takes effect.
type MaintainerView struct {
	UserID    string `json:"userId"`
	Name      string `json:"name"`
	Via       string `json:"via,omitempty"`
	RoleLabel string `json:"roleLabel"`
	Effective bool   `json:"effective"`
}

// StateMaintainers returns all effective entries with names and the elements
// u may change as a maintainer (for /api/state).
func StateMaintainers(tx store.DataTx, u *model.User, lng string) (map[string][]MaintainerView, map[string]string, error) {
	eff, err := effectiveMaintainers(tx)
	if err != nil {
		return nil, nil, err
	}
	users := map[string]*model.User{}
	out := map[string][]MaintainerView{}
	for key, list := range eff {
		for _, m := range list {
			acc, ok := users[m.UserID]
			if !ok {
				if acc, err = tx.User(m.UserID); err != nil {
					return nil, nil, err
				}
				users[m.UserID] = acc
			}
			if acc == nil {
				continue
			}
			out[key] = append(out[key], MaintainerView{UserID: acc.ID, Name: accounts.DisplayName(lng, acc), Via: m.Via, RoleLabel: accounts.RoleLabel(lng, acc.Role),
				Effective: acc.Active && acc.Role == model.RoleMaintainer})
		}
		sort.Slice(out[key], func(i, j int) bool {
			a, b := out[key][i], out[key][j]
			return a.Via == "" && b.Via != "" || (a.Via == "") == (b.Via == "") && a.Name < b.Name
		})
	}
	mine, err := maintScope(tx, u)
	return out, mine, err
}
