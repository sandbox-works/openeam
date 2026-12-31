package server

// Endpoints of the domain functions (server layer): manual maintenance,
// dependency graph, target state, audit log page and backup. The domain
// functions themselves are in manual.go, graph.go, picture.go, audit.go and
// backup.go and know nothing of HTTP.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/analysis"
	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// ---------------------------------------------------------------------------
// Endpoints of manual maintenance. Keys and relationship IDs are in the
// JSON body instead of the path, because they can contain any characters.
// Each change is exactly one transaction.
// ---------------------------------------------------------------------------

// writeUpdate runs fn as a transaction and answers: 400 with field for
// rejected input, 409 or 503 if the tenant was archived or cannot be used
// meanwhile, 500 for store errors (failSave), otherwise 200 with out.
func (sv *Server) writeUpdate(w http.ResponseWriter, r *http.Request, fn func(tx store.DataTx) error, out func() any) {
	sv.answerUpdate(w, r, sv.data(r).Update(fn), out)
}

// writePreview runs fn as a transaction that is rolled back and answers like
// writeUpdate; a cancelled request gets no answer.
func (sv *Server) writePreview(w http.ResponseWriter, r *http.Request, fn func(tx store.DataTx) error, out func() any) {
	err := sv.data(r).Preview(fn)
	if errors.Is(err, context.Canceled) && r.Context().Err() != nil {
		return
	}
	sv.answerUpdate(w, r, err, out)
}

// answerUpdate answers the result err of a change (see writeUpdate).
func (sv *Server) answerUpdate(w http.ResponseWriter, r *http.Request, err error, out func() any) {
	var ue *model.UserError
	var fe *maintenance.ForbiddenError
	var se *maintenance.StaleError
	var nf *maintenance.NotFoundError
	switch {
	case errors.As(err, &ue):
		writeJSON(w, 400, map[string]string{"error": lang.ErrorText(requestLang(r), ue), "field": ue.Field})
	case errors.As(err, &fe):
		failErr(w, r, 403, fe)
	case errors.As(err, &se):
		failErr(w, r, 409, se)
	case errors.As(err, &nf):
		failErr(w, r, 404, nf)
	case err != nil:
		failSave(w, r, err)
	default:
		writeJSON(w, 200, out())
	}
}

// DatesAnswer is the answer of POST /api/manual/dates: Undo goes back
// unchanged to POST /api/manual/dates/undo; Message says, in the language of
// the request, why a manual value does not apply (empty if all apply).
type DatesAnswer struct {
	OK          bool                   `json:"ok"`
	Undo        *maintenance.DatesUndo `json:"undo"`
	NotInEffect []string               `json:"notInEffect"`
	Message     string                 `json:"message,omitempty"`
}

func datesAnswer(lng string, res maintenance.DatesResult) DatesAnswer {
	a := DatesAnswer{OK: true, Undo: res.Undo, NotInEffect: res.NotInEffect}
	if res.Message != nil {
		a.Message = res.Message.In(lng)
	}
	return a
}

// previewPlanGaps says whether the preview calculates the gaps for every plan
// state. Measured on 15.11.2026 at 10 000 elements (tools/loadtest): 1.5 s
// without plan states, about 0.6 s more per plan state in the period with
// gaps, 6.1 s with seven; without gaps per plan state 4.7 s with seven. Over 5
// s is too slow, so: gaps only today and in the target state at the start of
// the period.
var previewPlanGaps = false

// previewContext reads the lead time of a preview (default 12, as in
// leadParam) and returns what the preview needs; false after an error answer.
func (sv *Server) previewContext(w http.ResponseWriter, r *http.Request, lead int) (maintenance.PreviewContext, bool) {
	if lead == 0 {
		lead = 12
	}
	if lead < 1 || lead > 60 {
		sv.answerUpdate(w, r, model.Reject("lead", "err.api.lead_range"), nil)
		return maintenance.PreviewContext{}, false
	}
	return maintenance.PreviewContext{Ctx: r.Context(), Lng: requestLang(r), Today: apiToday(), Lead: lead,
		Opt: analysis.PreviewOptions{PlanGaps: previewPlanGaps}}, true
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		failMsg(w, r, 400, "err.request.invalid", "error", err)
		return false
	}
	return true
}

func (sv *Server) manualRoutes(mux *http.ServeMux) {
	ok := func() any { return map[string]bool{"ok": true} }

	mux.HandleFunc("GET /api/manual/suggest-key", func(w http.ResponseWriter, r *http.Request) {
		var key string
		err := sv.data(r).View(func(tx store.DataTx) (err error) {
			key, err = maintenance.SuggestKey(tx, requestLang(r), r.URL.Query().Get("type"))
			return err
		})
		var ue *model.UserError
		switch {
		case errors.As(err, &ue):
			writeJSON(w, 400, map[string]string{"error": lang.ErrorText(requestLang(r), ue), "field": ue.Field})
		case err != nil:
			failErr(w, r, 500, err)
		default:
			writeJSON(w, 200, map[string]string{"key": key})
		}
	})

	mux.HandleFunc("POST /api/manual/element", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Type, Key, Name string
			Attrs           map[string]string // further fields
			Affects         string            // initiative for a gap or a portfolio decision: 'affects' to this element
			Effect          string            // effect of that 'affects', empty at a gap
		}
		if !decode(w, r, &in) {
			return
		}
		sv.writeUpdate(w, r, func(tx store.DataTx) error {
			return maintenance.CreateInitiativeFor(tx, in.Type, in.Key, in.Name, in.Attrs, in.Affects, in.Effect, actorOf(r))
		}, func() any { return map[string]string{"key": model.Trim(in.Key)} })
	})
	// Start and end of an initiative in one step, and taking it back With
	// preview: the consequences, nothing saved; with expect: save only if the
	// dates are still those of the preview (409 otherwise).
	mux.HandleFunc("POST /api/manual/dates", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Key, Start, End string
			Preview         bool
			Lead            int
			Expect          maintenance.Expect
		}
		if !decode(w, r, &in) {
			return
		}
		if in.Preview {
			pc, ok := sv.previewContext(w, r, in.Lead)
			if !ok {
				return
			}
			var res *maintenance.PreviewAnswer
			sv.writePreview(w, r, func(tx store.DataTx) (err error) {
				res, err = maintenance.PreviewDates(tx, in.Key, in.Start, in.End, actorOf(r), pc)
				return err
			}, func() any { return res })
			return
		}
		var res maintenance.DatesResult
		sv.writeUpdate(w, r, func(tx store.DataTx) (err error) {
			res, err = maintenance.SetDates(tx, in.Key, in.Start, in.End, in.Expect, actorOf(r))
			return err
		}, func() any { return datesAnswer(requestLang(r), res) })
	})
	mux.HandleFunc("POST /api/manual/dates/undo", func(w http.ResponseWriter, r *http.Request) {
		var in maintenance.DatesUndo
		if !decode(w, r, &in) {
			return
		}
		sv.writeUpdate(w, r, func(tx store.DataTx) error {
			return maintenance.UndoDates(tx, in, actorOf(r))
		}, ok)
	})

	mux.HandleFunc("POST /api/manual/element/delete", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Key string }
		if !decode(w, r, &in) {
			return
		}
		var n int
		sv.writeUpdate(w, r, func(tx store.DataTx) (err error) {
			n, err = maintenance.DeleteElement(tx, in.Key, actorOf(r))
			return err
		}, func() any { return map[string]int{"relations": n} })
	})

	// With preview (start, end and status of an initiative): the consequences,
	// nothing saved; with expect as for the dates.
	mux.HandleFunc("POST /api/manual/attr", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Key, Attr, Value string
			Preview          bool
			Lead             int
			Expect           maintenance.Expect
		}
		if !decode(w, r, &in) {
			return
		}
		if in.Preview {
			pc, ok := sv.previewContext(w, r, in.Lead)
			if !ok {
				return
			}
			var res *maintenance.PreviewAnswer
			sv.writePreview(w, r, func(tx store.DataTx) (err error) {
				res, err = maintenance.PreviewAttr(tx, in.Key, in.Attr, in.Value, actorOf(r), pc)
				return err
			}, func() any { return res })
			return
		}
		sv.writeUpdate(w, r, func(tx store.DataTx) error {
			return maintenance.SetAttrExpect(tx, in.Key, in.Attr, in.Value, in.Expect, actorOf(r))
		}, ok)
	})

	mux.HandleFunc("POST /api/manual/discard", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Key, Attr string }
		if !decode(w, r, &in) {
			return
		}
		sv.writeUpdate(w, r, func(tx store.DataTx) error { return maintenance.Discard(tx, in.Key, in.Attr, actorOf(r)) }, ok)
	})

	mux.HandleFunc("POST /api/manual/relation", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Type, From, To string
			Attrs          map[string]string
		}
		if !decode(w, r, &in) {
			return
		}
		var id string
		sv.writeUpdate(w, r, func(tx store.DataTx) (err error) {
			id, err = maintenance.AddRelation(tx, in.Type, in.From, in.To, in.Attrs, actorOf(r))
			return err
		}, func() any { return map[string]string{"id": id} })
	})

	mux.HandleFunc("POST /api/manual/relation/delete", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ ID string }
		if !decode(w, r, &in) {
			return
		}
		sv.writeUpdate(w, r, func(tx store.DataTx) error { return maintenance.DeleteRelation(tx, in.ID, actorOf(r)) }, ok)
	})

	// Set the 'Maintaining accounts' of an element: account IDs, the whole
	// list; inherited entries come from the parent element.
	mux.HandleFunc("POST /api/manual/maintainers", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Key   string   `json:"key"`
			Users []string `json:"users"`
		}
		if !decode(w, r, &in) {
			return
		}
		sv.writeUpdate(w, r, func(tx store.DataTx) error { return maintenance.SetMaintainers(tx, in.Key, in.Users, actorOf(r)) }, ok)
	})

	mux.HandleFunc("POST /api/manual/priority", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Priority int }
		if !decode(w, r, &in) {
			return
		}
		sv.writeUpdate(w, r, func(tx store.DataTx) error { return maintenance.SetPriority(tx, in.Priority, actorOf(r)) }, ok)
	})
}

// GET
// /api/graph?key=&dir=up|down&depth=3&mode=ist|ziel&date=&today=&lc=…&resp=&area=&areaSub=0
// (lc may occur several times; the graph can thus also be fetched as data)
func (sv *Server) graphRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/graph", func(w http.ResponseWriter, r *http.Request) {
		qs := r.URL.Query()
		q := analysis.GraphQuery{Key: qs.Get("key"), Dir: qs.Get("dir"), Depth: 3, Mode: qs.Get("mode"), Lang: requestLang(r),
			Date: qs.Get("date"), Today: qs.Get("today"), Lifecycle: qs["lc"], Resp: qs.Get("resp"),
			Area: qs.Get("area"), AreaOwn: qs.Get("areaSub") == "0"}
		if d := qs.Get("depth"); d != "" {
			n, err := strconv.Atoi(d)
			if err != nil {
				n = 0
			}
			q.Depth = n
		}
		var res analysis.GraphResult
		err := sv.data(r).View(func(tx store.DataTx) (err error) {
			res, err = analysis.BuildGraph(tx, q)
			return err
		})
		var ue *model.UserError
		switch {
		case errors.As(err, &ue):
			writeJSON(w, 400, map[string]string{"error": lang.ErrorText(requestLang(r), ue), "field": ue.Field})
		case err != nil:
			failErr(w, r, 500, err)
		default:
			writeJSON(w, 200, res)
		}
	})
}

// GET /api/picture?mode=ist|ziel&date=&today=
// For the current state today applies (default: today), for the target state date.
// planRoutes: plan states, right plan_edit; the ID is in the
// JSON body as with /api/manual/…. Reading is part of /api/state.
func (sv *Server) planRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/plans", func(w http.ResponseWriter, r *http.Request) {
		var in maintenance.PlanInput
		if !decode(w, r, &in) {
			return
		}
		var id string
		sv.writeUpdate(w, r, func(tx store.DataTx) error {
			p, err := maintenance.CreatePlan(tx, in, actorOf(r))
			if p != nil {
				id = p.ID
			}
			return err
		}, func() any { return map[string]any{"ok": true, "id": id} })
	})
	mux.HandleFunc("POST /api/plans/update", func(w http.ResponseWriter, r *http.Request) {
		var in maintenance.PlanInput
		if !decode(w, r, &in) {
			return
		}
		sv.writeUpdate(w, r, func(tx store.DataTx) error { return maintenance.UpdatePlan(tx, in, actorOf(r)) },
			func() any { return map[string]bool{"ok": true} })
	})
	mux.HandleFunc("POST /api/plans/delete", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID string `json:"id"`
		}
		if !decode(w, r, &in) {
			return
		}
		sv.writeUpdate(w, r, func(tx store.DataTx) error { return maintenance.DeletePlan(tx, in.ID, actorOf(r)) },
			func() any { return map[string]bool{"ok": true} })
	})
}

func (sv *Server) pictureRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/picture", func(w http.ResponseWriter, r *http.Request) {
		qs := r.URL.Query()
		mode, today := qs.Get("mode"), qs.Get("today")
		if today == "" {
			today = time.Now().Format("2006-01-02")
		}
		date := today
		if mode == model.ModeTarget && qs.Get("date") != "" {
			date = qs.Get("date")
		}
		var pic *analysis.Picture
		err := sv.data(r).View(func(tx store.DataTx) error {
			prio, err := tx.Sources()
			if err != nil {
				return err
			}
			pic, err = analysis.BuildPicture(tx, prio, requestLang(r), mode, date, today)
			return err
		})
		var ue *model.UserError
		switch {
		case errors.As(err, &ue):
			writeJSON(w, 400, map[string]string{"error": lang.ErrorText(requestLang(r), ue), "field": ue.Field})
		case err != nil:
			failErr(w, r, 500, err)
		default:
			writeJSON(w, 200, pic)
		}
	})
}

// GET /api/compare?from=&to=&lead=: plan comparison for the difference view;
// from defaults to today, to is required. Same answer as /api/v1/compare.
func (sv *Server) compareRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/compare", func(w http.ResponseWriter, r *http.Request) {
		today := time.Now().Format("2006-01-02")
		from, to, lead, err := compareParams(r, today)
		var out APICompare
		if err == nil {
			err = sv.data(r).View(func(tx store.DataTx) (err error) {
				out, err = compareView(tx, requestLang(r), from, to, today, lead)
				return err
			})
		}
		var ue *model.UserError
		switch {
		case errors.As(err, &ue):
			writeJSON(w, 400, map[string]string{"error": lang.ErrorText(requestLang(r), ue), "field": ue.Field})
		case err != nil:
			failErr(w, r, 500, err)
		default:
			writeJSON(w, 200, out)
		}
	})
}

// GET /api/portfolio?mode=&date=&lead=: same answer as /api/v1/portfolio.
func (sv *Server) portfolioRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/portfolio", func(w http.ResponseWriter, r *http.Request) {
		out, err := sv.portfolioView(r, requestLang(r))
		var ue *model.UserError
		switch {
		case errors.As(err, &ue):
			writeJSON(w, 400, map[string]string{"error": lang.ErrorText(requestLang(r), ue), "field": ue.Field})
		case err != nil:
			failErr(w, r, 500, err)
		default:
			writeJSON(w, 200, out)
		}
	})
}

// keyEntry says whether an entry of the system log is about an access key
// (token_…): its object and text name the label of the key, its source and
// tenant, which belong to the tenant; the page of the system log shows only
// kind, account, time and address of such entries.
func keyEntry(e model.AuditEntry) bool { return strings.HasPrefix(e.Action, "token_") }

// auditSource is what an audit page reads: the accounts known to the file
// (in a data file the mirror of the members) and the entries. Both a data
// file and the central file offer it.
type auditSource interface {
	Users() ([]*model.User, error)
	AuditQuery(f store.AuditFilter) ([]model.AuditEntry, int, error)
}

// auditPage answers a page of an audit log with filter and pages (/api/audit
// for the log of the landscape or of a tenant, /api/system/audit for the
// system log): view runs the reading in one transaction of the right file;
// actions are the kinds offered in the filter.
func auditPage(w http.ResponseWriter, r *http.Request, view func(fn func(tx auditSource) error) error, actions []string, hide func(e model.AuditEntry) bool) {
	f, page, err := accounts.ParseAuditFilter(r.URL.Query())
	if err != nil {
		ue := err.(*model.UserError)
		writeJSON(w, 400, map[string]string{"error": lang.ErrorText(requestLang(r), ue), "field": ue.Field})
		return
	}
	lng := requestLang(r)
	out := accounts.AuditPage{Page: page, PageSize: f.Limit, Entries: []accounts.AuditEntryView{}, Users: []accounts.AuditUser{}}
	err = view(func(tx auditSource) error {
		us, err := tx.Users()
		if err != nil {
			return err
		}
		byID := map[string]*model.User{}
		for _, u := range us {
			byID[u.ID] = u
			out.Users = append(out.Users, accounts.AuditUser{ID: u.ID, Name: accounts.DisplayName(lng, u), Username: u.Username, Active: u.Active})
		}
		es, total, err := tx.AuditQuery(f)
		if err != nil {
			return err
		}
		out.Total = total
		for _, e := range es {
			v := accounts.AuditEntryView{AuditEntry: e, ActionLabel: accounts.AuditLabel(lng, e.Action)}
			if e.Msg != nil { // summary text in the language of the reader
				v.Detail, v.Msg = e.Msg.In(lng), nil
			}
			if hide != nil && hide(e) { // object and text withheld, kind, who and when stay
				v.Object, v.Detail = lang.T(lng, "audit.object.hidden"), ""
			}
			if u := byID[e.UserID]; u != nil {
				v.User, v.Username = accounts.DisplayName(lng, u), u.Username
			}
			out.Entries = append(out.Entries, v)
		}
		return nil
	})
	if err != nil {
		failErr(w, r, 500, err)
		return
	}
	out.Pages = max(1, (out.Total+f.Limit-1)/f.Limit)
	for _, a := range actions {
		out.Actions = append(out.Actions, accounts.AuditActionView{ID: a, Label: accounts.AuditLabel(lng, a)})
	}
	writeJSON(w, 200, out)
}

func (sv *Server) auditRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/audit", func(w http.ResponseWriter, r *http.Request) {
		auditPage(w, r, func(fn func(tx auditSource) error) error {
			return sv.data(r).View(func(tx store.DataTx) error { return fn(tx) })
		}, accounts.AuditActions, nil)
	})

	// The system log of the multi-tenant mode: only the central file
	// (accounts, tenants, members, backups, exports, sign-ins), never a data
	// file of a tenant; only for the administration of the program
	// (systemRoutes), 400 in single mode (there /api/audit shows it all).
	mux.HandleFunc("GET /api/system/audit", func(w http.ResponseWriter, r *http.Request) {
		if sv.singleModeRefused(w, r) {
			return
		}
		auditPage(w, r, func(fn func(tx auditSource) error) error {
			return sv.accounts().View(func(tx store.AccountTx) error { return fn(tx) })
		}, accounts.SystemAuditActions, keyEntry)
	})
}

// POST /api/backup: create a backup. Response: path and size; in
// multi-tenant mode a backup of the active tenant with time and size
// (backupOwnTenant).
func (sv *Server) backupRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/backup", func(w http.ResponseWriter, r *http.Request) {
		if sv.Multi() { // only the active tenant of the session
			sv.backupOwnTenant(w, r)
			return
		}
		db, ok := sv.repo.(*store.SQLiteRepo)
		if !ok || db.Location() == "" {
			failMsg(w, r, 400, "err.backup.no_file")
			return
		}
		path, err := db.Backup(db.BackupDir(), time.Now())
		if err != nil {
			failMsg(w, r, 500, "err.backup.failed", "error", err)
			return
		}
		var size int64
		if fi, err := os.Stat(path); err == nil {
			size = fi.Size()
		}
		if err := sv.data(r).Update(func(tx store.DataTx) error {
			return actorOf(r).Log(tx, "backup", filepath.Base(path), lang.NewMsg("audit.backup", "kb", (size+1023)/1024))
		}); err != nil {
			failMsg(w, r, 500, "err.backup.not_logged", "error", err)
			return
		}
		writeJSON(w, 200, map[string]any{"path": path, "size": size})
	})
}
