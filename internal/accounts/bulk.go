package accounts

// Bulk creation of accounts with a membership each, from a table: one row per
// person and tenant with username, display name, tenant (number or name) and
// role there. The plan is computed twice, for the preview and in the
// transaction that carries it out; a check value over the plan ties both
// together, so nothing is done that the administrator has not seen.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// Limits of one bulk creation.
const (
	// BulkMaxRows is the largest number of rows (without the header).
	BulkMaxRows = 1000
	// BulkMaxNew is the largest number of new accounts in one run.
	BulkMaxNew = 200
	// BulkMaxBytes is the largest file.
	BulkMaxBytes = 1 << 20
)

// Actions of a row in the plan.
const (
	// BulkCreate creates the account and its membership.
	BulkCreate = "create"
	// BulkMember makes an existing account (or one created in an earlier
	// row) a member.
	BulkMember = "member"
	// BulkRole gives a member a new role in the tenant.
	BulkRole = "role"
	// BulkUnchanged: already a member with this role.
	BulkUnchanged = "unchanged"
	// BulkError: the row has an error and is not carried out.
	BulkError = "error"
)

// ErrBulkStale says that the plan in the transaction differs from the plan
// the preview showed (check value); nothing has been done.
var ErrBulkStale = errors.New("bulk plan changed since the preview")

// BulkRow is one row of the plan. Error and Hint are texts in the language
// of the request; the check value uses neither.
type BulkRow struct {
	Line        int    `json:"line"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Tenant      int64  `json:"tenant"`
	TenantName  string `json:"tenantName"`
	Role        string `json:"role"`
	RoleLabel   string `json:"roleLabel"`
	Action      string `json:"action"`
	Error       string `json:"error,omitempty"`
	Hint        string `json:"hint,omitempty"`
	errKey      string // the error in English, for the check value
	userID      string // the existing account
}

// BulkCounts sums up a plan: new accounts, memberships set or changed,
// rows without change and rows with errors.
type BulkCounts struct {
	Accounts  int `json:"accounts"`
	Members   int `json:"members"`
	Unchanged int `json:"unchanged"`
	Errors    int `json:"errors"`
}

// BulkPlan is the plan of a bulk creation with its check value.
type BulkPlan struct {
	Rows   []BulkRow  `json:"rows"`
	Counts BulkCounts `json:"counts"`
	Check  string     `json:"check"`
}

// bulkColumns are the columns of the table; the header is recognised in
// every language (key, display text, alias).
var bulkColumns = []struct {
	key, text string
	required  bool
}{
	{"username", "bulk.column.username", true},
	{"display_name", "bulk.column.display_name", false},
	{"tenant", "bulk.column.tenant", true},
	{"role", "bulk.column.role", false},
}

// bulkRoles are the roles a row may give, in the order of the hint.
var bulkRoles = []string{model.RoleReader, model.RoleMaintainer, model.RoleArchitect, model.RoleAdmin}

// PlanBulk computes the plan for a table (first non-empty row = header);
// lines[i] is the line of row i in the file (nil: i+1). An error of the
// whole file (columns, limits) is a *model.UserError; an error in a row
// stands in the row.
func PlanBulk(tx store.AccountTx, table [][]string, lines []int, lng string) (*BulkPlan, error) {
	lineOf := func(i int) int {
		if i < len(lines) {
			return lines[i]
		}
		return i + 1
	}
	head := -1
	for i, row := range table {
		if !blankRow(row) {
			head = i
			break
		}
	}
	if head < 0 {
		return nil, model.Reject("csv", "err.bulk.empty")
	}
	col := map[string]int{}
	for i, cell := range table[head] {
		for _, c := range bulkColumns {
			if !bulkHeader(cell, c.key, c.text) {
				continue
			}
			if _, twice := col[c.key]; twice {
				return nil, model.Reject("csv", "err.bulk.column_twice", "column", lang.T(lng, c.text))
			}
			col[c.key] = i
		}
	}
	for _, c := range bulkColumns {
		if _, ok := col[c.key]; c.required && !ok {
			return nil, model.Reject("csv", "err.bulk.column_missing", "column", lang.T(lng, c.text))
		}
	}
	var data []int
	for i := head + 1; i < len(table); i++ {
		if !blankRow(table[i]) {
			data = append(data, i)
		}
	}
	if len(data) == 0 {
		return nil, model.Reject("csv", "err.bulk.empty")
	}
	if len(data) > BulkMaxRows {
		return nil, model.Reject("csv", "err.bulk.too_many_rows", "rows", len(data), "max", BulkMaxRows)
	}
	tenants, err := tx.Tenants()
	if err != nil {
		return nil, err
	}
	byID, byName := map[int64]model.Tenant{}, map[string]model.Tenant{}
	for _, t := range tenants {
		if t.Status == model.TenantDeleted { // gone; its placeholder name is no name
			continue
		}
		byID[t.ID] = *t
		byName[lang.Fold(t.Name)] = *t
	}
	plan := &BulkPlan{Rows: []BulkRow{}}
	created := map[string]bulkNew{}
	seen := map[string]int{} // username and tenant → line
	for _, i := range data {
		cell := func(key string) string {
			if c, ok := col[key]; ok && c < len(table[i]) {
				return strings.TrimSpace(table[i][c])
			}
			return ""
		}
		row := BulkRow{Line: lineOf(i), Username: cell("username"), DisplayName: cell("display_name")}
		fail := func(err error) {
			if row.Action != BulkError {
				row.Action, row.Error, row.errKey = BulkError, lang.ErrorText(lng, err), lang.ErrorText("en", err)
			}
		}
		if name, err := NormalizeUsername(row.Username); err != nil {
			fail(err)
		} else {
			row.Username = name
		}
		if t, err := bulkTenant(cell("tenant"), byID, byName); err != nil {
			fail(err)
		} else {
			row.Tenant, row.TenantName = t.ID, t.Name
		}
		if role, err := bulkRole(cell("role")); err != nil {
			fail(err)
		} else {
			row.Role, row.RoleLabel = role, RoleLabel(lng, role)
		}
		if row.Action != BulkError {
			if err := planBulkRow(tx, &row, lng, created, seen); err != nil {
				var ue *model.UserError
				if !errors.As(err, &ue) {
					return nil, err
				}
				fail(err)
			}
		}
		if row.Action == BulkCreate {
			created[row.Username] = bulkNew{row.DisplayName, row.Line}
		}
		if row.Action != BulkError {
			seen[row.Username+"\x00"+strconv.FormatInt(row.Tenant, 10)] = row.Line
		}
		plan.Rows = append(plan.Rows, row)
	}
	h := sha256.New()
	for _, r := range plan.Rows {
		switch r.Action {
		case BulkCreate:
			plan.Counts.Accounts++
			plan.Counts.Members++
		case BulkMember, BulkRole:
			plan.Counts.Members++
		case BulkUnchanged:
			plan.Counts.Unchanged++
		case BulkError:
			plan.Counts.Errors++
		}
		fmt.Fprintf(h, "%d\x1f%s\x1f%s\x1f%d\x1f%s\x1f%s\x1f%s\x1f%s\x1e", r.Line, r.Username, r.DisplayName, r.Tenant, r.Role, r.Action, r.errKey, r.userID)
	}
	if plan.Counts.Accounts > BulkMaxNew {
		return nil, model.Reject("csv", "err.bulk.too_many_new", "count", plan.Counts.Accounts, "max", BulkMaxNew)
	}
	plan.Check = hex.EncodeToString(h.Sum(nil))
	return plan, nil
}

// bulkNew is an account created in an earlier row of the same table.
type bulkNew struct {
	display string
	line    int
}

// planBulkRow decides the action of a row without errors so far: a new
// account, a new membership, a new role or nothing.
func planBulkRow(tx store.AccountTx, row *BulkRow, lng string, created map[string]bulkNew, seen map[string]int) error {
	if line, ok := seen[row.Username+"\x00"+strconv.FormatInt(row.Tenant, 10)]; ok {
		return model.Reject("username", "err.bulk.duplicate", "line", line)
	}
	if p, ok := created[row.Username]; ok { // created in an earlier row
		if row.DisplayName != "" && row.DisplayName != p.display {
			return model.Reject("displayName", "err.bulk.display_differs", "line", p.line)
		}
		row.DisplayName, row.Action = p.display, BulkMember
		return nil
	}
	u, err := tx.UserByName(row.Username)
	if err != nil {
		return err
	}
	if u == nil {
		if row.DisplayName == "" {
			row.DisplayName = row.Username
		}
		row.Action = BulkCreate
		return nil
	}
	if u.Kind == model.KindService {
		return model.Reject("username", "err.tenant.service_member", "name", row.Username)
	}
	row.userID = u.ID
	if row.DisplayName != "" && row.DisplayName != u.DisplayName {
		row.Hint = lang.T(lng, "bulk.hint.display_name", "name", u.DisplayName)
	}
	row.DisplayName = u.DisplayName
	role, member, err := MemberRole(tx, u.ID, row.Tenant)
	switch {
	case err != nil:
		return err
	case !member:
		row.Action = BulkMember
	case role == row.Role:
		row.Action = BulkUnchanged
	default:
		row.Action = BulkRole
		row.Hint = strings.TrimSpace(row.Hint + " " + lang.T(lng, "bulk.hint.role", "before", RoleLabel(lng, role)))
	}
	return nil
}

// bulkTenant finds the tenant of a cell: its number or its name (upper and
// lower case do not count).
func bulkTenant(v string, byID map[int64]model.Tenant, byName map[string]model.Tenant) (model.Tenant, error) {
	if v == "" {
		return model.Tenant{}, model.Reject("tenant", "err.bulk.tenant_missing")
	}
	if n, err := strconv.ParseInt(v, 10, 64); err == nil {
		if t, ok := byID[n]; ok {
			return usableBulkTenant(t)
		}
	} else if t, ok := byName[lang.Fold(v)]; ok {
		return usableBulkTenant(t)
	}
	return model.Tenant{}, model.Reject("tenant", "err.bulk.tenant_unknown", "tenant", v)
}

// usableBulkTenant refuses an archived tenant: its members rest.
func usableBulkTenant(t model.Tenant) (model.Tenant, error) {
	if t.Status == model.TenantArchived {
		return model.Tenant{}, model.Reject("tenant", "err.tenant.is_archived", "name", t.Name)
	}
	return t, nil
}

// bulkRole recognises a role in any language; empty means architect.
func bulkRole(v string) (string, error) {
	if v == "" {
		return model.RoleArchitect, nil
	}
	for _, role := range bulkRoles {
		for _, s := range lang.Spellings(role, "role.label."+role) {
			if lang.Fold(s) == lang.Fold(v) {
				return role, nil
			}
		}
	}
	return "", model.Reject("role", "err.bulk.role_unknown", "role", v)
}

// bulkHeader says whether a header cell names the column key.
func bulkHeader(cell, key, text string) bool {
	for _, s := range lang.Spellings(key, text) {
		if lang.Fold(s) == lang.Fold(cell) {
			return true
		}
	}
	return false
}

func blankRow(row []string) bool {
	for _, c := range row {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

// BulkPasswords returns a start password for every new account of the plan
// and its hash, computed by workers goroutines at once, outside of any
// transaction (the hashes take most of the time of a bulk creation).
func BulkPasswords(plan *BulkPlan, workers int) (pw, hashes map[string]string, err error) {
	pw, hashes = map[string]string{}, map[string]string{}
	var names []string
	for _, r := range plan.Rows {
		if r.Action == BulkCreate {
			pw[r.Username] = ReadablePassword()
			names = append(names, r.Username)
		}
	}
	if workers < 1 {
		workers = 1
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	next := make(chan string)
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for name := range next {
				h, e := HashPassword(pw[name])
				mu.Lock()
				hashes[name] = h
				if e != nil && err == nil {
					err = e
				}
				mu.Unlock()
			}
		}()
	}
	for _, name := range names {
		next <- name
	}
	close(next)
	wg.Wait()
	return pw, hashes, err
}

// ApplyBulk carries out a plan computed in the same transaction (PlanBulk):
// creates the new accounts with their start password (pw, hashes from
// BulkPasswords; to be changed at the first login) and the role "no
// system role", and sets the memberships. Rows with errors and rows
// without change are left out. Each account and membership gets its entry
// in the system log, by the administrator by.
func ApplyBulk(tx store.AccountTx, by string, plan *BulkPlan, pw, hashes map[string]string, remote string, now time.Time) error {
	for _, r := range plan.Rows {
		if r.Action == BulkCreate {
			if pw[r.Username] == "" || hashes[r.Username] == "" {
				return fmt.Errorf("no start password for %s", r.Username)
			}
			role, err := storedSystemRole(SystemRoleNone)
			if err != nil {
				return err
			}
			u, err := createUser(tx, NewUser{Username: r.Username, DisplayName: r.DisplayName, Role: role,
				Password: pw[r.Username], MustChangePassword: true, MultiTenant: true}, hashes[r.Username], now)
			if err != nil {
				return err
			}
			if err := tx.AddAudit(AuditEntry(now, by, "account_created", u.Username,
				lang.NewMsg("audit.account_created", "role", SystemRoleArg(SystemRoleNone)), remote)); err != nil {
				return err
			}
		}
		switch r.Action {
		case BulkCreate, BulkMember, BulkRole:
			if _, err := SetMembership(tx, by, r.Tenant, r.Username, r.Role, remote, now); err != nil {
				return err
			}
		}
	}
	return nil
}
