// Package server is the HTTP server of OpenEAM: endpoints under /api/…, the
// view for /api/state and delivery of the UI (embedded, package web). It
// handles login and roles; data sits behind the store interface
// (internal/store). Layer server, above maintenance and below main; the
// program start is in main.go in the root folder.
package server

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/analysis"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/maintenance"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/oplog"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
	"github.com/sandbox-works/openeam/web"
)

// cli returns a text for the terminal (start options, notes, start errors),
// always German: at start there is no account and no browser yet.
func cli(key string, kv ...any) string { return lang.Tr(lang.Default, key, kv...) }

// webHandler serves the UI. Embedded files have no
// modification date; without headers a browser could take the old
// app.js for the new page after an update. So it asks every time
// (no-cache) and, with the same ETag, gets only 'not modified'.
func webHandler(sub fs.FS) http.Handler {
	h := sha256.New()
	fs.WalkDir(sub, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := fs.ReadFile(sub, p)
			io.WriteString(h, p)
			h.Write(b)
		}
		return nil
	})
	etag := `"` + hex.EncodeToString(h.Sum(nil))[:16] + `"`
	files := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("ETag", etag) // FileServer then answers with 304 by itself
		files.ServeHTTP(w, r)
	})
}

// Upload is a file uploaded for the import, kept in memory for the import wizard.
type Upload struct {
	UserID   string // only the account that uploaded the file can import it
	Tenant   int64  // and only into the tenant it was uploaded in (multi-tenant mode)
	Filename string
	Sheets   []importer.Sheet
	Created  time.Time
	Size     int64 // estimated memory of Sheets (importer.SheetsSize)
}

// NewServer builds the server for the start: store and trusted
// web servers (-behind-proxy, otherwise empty).
func NewServer(repo store.Repository, proxies []netip.Prefix) *Server {
	return &Server{repo: repo, proxies: proxies}
}

// Server holds the store and the in-memory state of the running program.
type Server struct {
	repo      store.Repository
	tenants   *store.TenantFiles // multi-tenant mode: data files; nil = single mode
	mu        sync.Mutex         // protects setupCode and the creation of uploads
	uploads   *uploadStore       // uploads of the import wizard (uploads.go)
	setupCode string             // setup code, as long as there is no account
	slots     chan struct{}      // concurrent password checks
	proxies   []netip.Prefix     // trusted web servers (-behind-proxy), otherwise empty
	limiter   rateLimiter        // rate limit for /api/v1 (apiv1.go)
	jobs      map[int64]bool     // tenants with a running backup, restore or export (sv.mu; 0 = single mode)
	bulk      bool               // a bulk export of all tenants runs (sv.mu)
	bulkLim   bulkLimits         // limits of the bulk export; zero = defaults (tests lower them)
	// Version is the program version, set by main; empty in tests unless a
	// test sets it, then shown as "dev".
	Version string
}

// accounts returns the store of the accounts: sessions, failed attempts,
// accounts and access keys (multi-tenant mode): the one file in single mode,
// the central file in multi-tenant mode.
func (sv *Server) accounts() store.AccountStore { return store.AccountsOf(sv.repo) }

// centralHealthy is the status check of the central file in multi-tenant
// mode: a reading transaction works and the schema is the one of this
// program. It resolves no tenant and reads no landscape.
func (sv *Server) centralHealthy() error {
	if err := sv.accounts().View(func(tx store.AccountTx) error { _, err := tx.User(""); return err }); err != nil {
		return err
	}
	return store.SchemaCurrent(sv.repo)
}

// data returns the store of the landscape for a request (multi-tenant mode).
// Handlers take the landscape only from here. In single mode every request
// gets the one file; in multi-tenant mode the data file of the tenant withAuth
// put into the context (from the session or the key, never from request
// parameters).
func (sv *Server) data(r *http.Request) store.DataStore {
	var d store.DataStore
	if sv.tenants == nil {
		d = store.DataOf(sv.repo)
	} else {
		d = sv.tenantData(requestTenant(r))
	}
	if ta := requestAPIToken(r); ta != nil {
		return keyGuard{DataStore: d, sv: sv, id: ta.Token.ID}
	}
	return d
}

// joint returns accounts and landscape in one transaction, single mode
// only: a new delivery key with a new source. In multi-tenant mode the
// two files get two nested transactions (POST /api/tokens).
func (sv *Server) joint(r *http.Request) store.Repository { return sv.repo }

// version returns the program version for responses, "dev" if none is set.
func (sv *Server) version() string {
	if sv.Version == "" {
		return "dev"
	}
	return sv.Version
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// failMsg writes an error with a message from the language file, in the language of the
// request (requestLang).
func failMsg(w http.ResponseWriter, r *http.Request, status int, key string, kv ...any) {
	if status >= 500 { // every 500 goes to the operations log, in the language of the program
		oplog.UIError.Log("method", r.Method, "path", r.URL.Path, "status", status, "error", lang.Tr(lang.Default, key, kv...))
	}
	fail(w, status, lang.Tr(requestLang(r), key, kv...))
}

// failSave answers a change that could not be stored for a reason outside
// the input: 409 if the tenant was archived or deleted while the request
// ran, 503 if its data file cannot be used (both as in failErr and
// /api/v1), otherwise 500.
func failSave(w http.ResponseWriter, r *http.Request, err error) {
	if archivedErr(err) || unavailableErr(err) {
		failErr(w, r, 503, err)
		return
	}
	failMsg(w, r, 500, "err.save_failed", "error", err)
}

// uploadGone answers an import whose uploaded file is no longer there: 400,
// or as in failSave if it went because the tenant was archived or deleted
// while the request ran (closing a tenant drops its uploads).
func (sv *Server) uploadGone(w http.ResponseWriter, r *http.Request) {
	if sv.Multi() {
		if err := sv.tenants.Check(requestTenant(r)); archivedErr(err) || unavailableErr(err) {
			failSave(w, r, err)
			return
		}
	}
	failMsg(w, r, 400, "err.upload.gone")
}

// failErr writes an error as text in the language of the request (errText).
func failErr(w http.ResponseWriter, r *http.Request, status int, err error) {
	if archivedErr(err) { // the tenant was archived while the request ran
		writeArchived(w, r)
		return
	}
	if unavailableErr(err) { // data file of the tenant: general text, cause in the log once
		fail(w, 503, lang.Tr(requestLang(r), "err.store.tenant_unavailable"))
		return
	}
	if status >= 500 {
		oplog.UIError.Log("method", r.Method, "path", r.URL.Path, "status", status, "error", err)
	}
	fail(w, status, lang.ErrorText(requestLang(r), err))
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Routes returns the complete handler: sender and HTTPS (network.go),
// security headers, protection against foreign sites (CSRF), login and rights,
// then the endpoints.
func (sv *Server) Routes() http.Handler {
	sv.uploadStore()
	if sv.slots == nil {
		sv.slots = make(chan struct{}, 4)
	}
	mux := sv.mux()
	return sv.withNetwork(securityHeaders(http.NewCrossOriginProtection().Handler(sv.withAuth(mux))))
}

func (sv *Server) mux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("GET /", webHandler(web.Files))

	// View for the UI. Parameters as for /api/gaps (lead, date)
	// for the marks of the map (marks).
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		date, lead, ok := gapParams(w, r)
		if !ok {
			return
		}
		var v StateView
		admin := accounts.Allowed(requestUser(r), accounts.ActViewServerInfo, nil)
		loc := ""
		if admin && !sv.Multi() { // in multi-tenant mode no paths of the server for tenant admins
			loc = sv.data(r).Location()
		}
		var markErr error
		err := sv.data(r).View(func(tx store.DataTx) (err error) {
			if v, err = buildView(tx, loc, requestLang(r)); err != nil {
				return err
			}
			if v.Maintainers, v.Mine, err = maintenance.StateMaintainers(tx, requestUser(r), requestLang(r)); err != nil {
				return err
			}
			v.Marks, markErr = analysis.MapMarks(tx, requestLang(r), date, lead)
			return markErr
		})
		if markErr != nil {
			failErr(w, r, 400, markErr)
			return
		}
		if err != nil {
			failErr(w, r, 500, err)
			return
		}
		writeJSON(w, 200, v)
	})

	// Gap analysis. Parameters: lead = support lead time in months (1 to 60,
	// default 12), date = reference date YYYY-MM-DD (default today).
	mux.HandleFunc("GET /api/gaps", func(w http.ResponseWriter, r *http.Request) {
		date, lead, ok := gapParams(w, r)
		if !ok {
			return
		}
		var rep analysis.GapReport
		var gapErr error
		err := sv.data(r).View(func(tx store.DataTx) error {
			rep, gapErr = analysis.Gaps(tx, requestLang(r), date, lead)
			return gapErr
		})
		if gapErr != nil {
			failErr(w, r, 400, gapErr)
			return
		}
		if err != nil {
			failErr(w, r, 500, err)
			return
		}
		writeJSON(w, 200, rep)
	})

	sv.authRoutes(mux)
	sv.tenantRoutes(mux)
	sv.userAdminRoutes(mux)
	sv.tenantAdminRoutes(mux)
	sv.bulkRoutes(mux)
	sv.tenantBackupRoutes(mux)
	sv.tenantLifecycleRoutes(mux)
	sv.tenantArchiveRoutes(mux)
	sv.tenantTemplateRoutes(mux)
	sv.exportRoutes(mux)
	sv.bulkExportRoutes(mux)
	sv.manualRoutes(mux)
	sv.graphRoutes(mux)
	sv.pictureRoutes(mux)
	sv.compareRoutes(mux)
	sv.portfolioRoutes(mux)
	sv.planRoutes(mux)
	sv.backupRoutes(mux)
	sv.auditRoutes(mux)
	sv.tokenAdminRoutes(mux)
	sv.apiV1Routes(mux)

	mux.HandleFunc("POST /api/reset", func(w http.ResponseWriter, r *http.Request) {
		err := sv.data(r).Update(func(tx store.DataTx) error {
			els, err := tx.Elements()
			if err != nil {
				return err
			}
			rels, err := tx.Relations()
			if err != nil {
				return err
			}
			if err := tx.Reset(); err != nil {
				return err
			}
			return actorOf(r).Log(tx, "reset_all", "", lang.NewMsg("audit.reset_all_summary", "elements", lang.NewMsg("fmt.count.elements", "n", len(els)),
				"relations", lang.NewMsg("fmt.count.relations", "n", len(rels))))
		})
		if err != nil {
			failErr(w, r, 500, err)
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	})

	// Import templates for download (templates.go)
	mux.HandleFunc("GET /api/templates", func(w http.ResponseWriter, r *http.Request) {
		tp := importer.TemplateByID(r.URL.Query().Get("level"))
		if tp == nil {
			var ids []string
			for _, t := range importer.Templates {
				ids = append(ids, t.ID)
			}
			failMsg(w, r, 400, "err.template.unknown", "allowed", strings.Join(ids, ", "))
			return
		}
		// Language of the UI (account before browser), lang=… takes precedence; an
		// additional language whose texts exceed the limits of Excel gets
		// the German template.
		lng := requestLang(r)
		if q := r.URL.Query().Get("lang"); lang.Known(q) {
			lng = q
		}
		b, err := tp.Build(lng)
		if err != nil && lng != lang.Default {
			lng = lang.Default
			b, err = tp.Build(lng)
		}
		if err != nil {
			failMsg(w, r, 500, "err.template.failed", "error", err)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", `attachment; filename="`+tp.FileName(lng)+`"`)
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(b)
	})
	mux.HandleFunc("POST /api/import/upload", func(w http.ResponseWriter, r *http.Request) {
		ups := sv.uploadStore()
		r.Body = http.MaxBytesReader(w, r.Body, ups.lim.file)
		if err := r.ParseMultipartForm(ups.lim.file); err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				failMsg(w, r, 413, "err.upload.file_too_large", "mb", ups.lim.file>>20)
				return
			}
			failMsg(w, r, 400, "err.upload.unreadable", "error", err)
			return
		}
		f, hdr, err := r.FormFile("file")
		if err != nil {
			failMsg(w, r, 400, "err.upload.no_file")
			return
		}
		defer f.Close()
		data, err := io.ReadAll(f)
		if err != nil {
			failErr(w, r, 400, err)
			return
		}
		sheets, err := importer.ReadSheets(hdr.Filename, data)
		data = nil
		if err != nil {
			var le *importer.LimitError
			if errors.As(err, &le) {
				failErr(w, r, 413, err)
				return
			}
			failErr(w, r, 400, err)
			return
		}
		id := newID()
		up := &Upload{UserID: requestUser(r).ID, Tenant: requestTenant(r), Filename: hdr.Filename, Sheets: sheets, Size: uploadSize(sheets)}
		if err := ups.put(id, up); err != nil {
			writeUploadError(w, r, err)
			return
		}

		type sheetInfo struct {
			Name    string     `json:"name"`
			Headers []string   `json:"headers"`
			Count   int        `json:"count"`
			Target  string     `json:"target"`
			Sample  [][]string `json:"sample"`
			Hint    string     `json:"hint"` // sheet name deliberately not recognised (SheetNameHint)
		}
		out := struct {
			UploadID string      `json:"uploadId"`
			Filename string      `json:"filename"`
			Sheets   []sheetInfo `json:"sheets"`
		}{UploadID: id, Filename: hdr.Filename}
		for _, sh := range sheets {
			si := sheetInfo{Name: sh.Name, Headers: []string{}, Sample: [][]string{}, Target: importer.GuessTarget(sh.Name)}
			if h := importer.SheetNameHint(sh.Name, false); h != nil {
				si.Hint = h.In(requestLang(r))
			}
			if len(sh.Rows) > 0 {
				for _, h := range sh.Rows[0] {
					si.Headers = append(si.Headers, model.Trim(h))
				}
				si.Count = len(sh.Rows) - 1
				for i := 1; i < len(sh.Rows) && i <= 4; i++ {
					row := make([]string, len(si.Headers))
					copy(row, sh.Rows[i])
					si.Sample = append(si.Sample, row)
				}
			}
			out.Sheets = append(out.Sheets, si)
		}
		writeJSON(w, 200, out)
	})

	mux.HandleFunc("POST /api/import/mapping", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Target  string   `json:"target"`
			Headers []string `json:"headers"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			failErr(w, r, 400, err)
			return
		}
		var sg importer.MappingSuggestion
		err := sv.data(r).View(func(tx store.DataTx) (err error) {
			sg, err = importer.Suggest(tx, in.Target, in.Headers)
			return err
		})
		if err != nil {
			failErr(w, r, 500, err)
			return
		}
		writeJSON(w, 200, sg)
	})

	run := func(commit bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var req importer.Request
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				failErr(w, r, 400, err)
				return
			}
			req.Lang = requestLang(r)
			up := sv.upload(r, req.UploadID)
			if up == nil {
				sv.uploadGone(w, r)
				return
			}
			var rows [][]string
			for _, sh := range up.Sheets {
				if sh.Name == req.Sheet {
					rows = sh.Rows
				}
			}
			if rows == nil {
				failMsg(w, r, 400, "err.upload.sheet_missing")
				return
			}
			act := actorOf(r)
			now := act.Now
			req.By = act.UserID
			req.MayDecide = accounts.Allowed(requestUser(r), accounts.ActDecide, nil)
			req.File = up.Filename
			var res importer.Result
			var importErr error // errors in the import itself (400), as opposed to saving (500)
			work := func(tx store.DataTx) error {
				if err := keepPriority(tx, requestUser(r), req.Source, &req.Priority); err != nil {
					return err
				}
				oldPrio, existed, err := accounts.SourcePrio(tx, req.Source)
				if err != nil {
					return err
				}
				res, importErr = importer.Apply(tx, req, rows, now)
				if importErr != nil || !commit {
					return importErr
				}
				if req.Atomic && res.Errors > 0 {
					importErr = importer.AtomicFailed(res.Errors) // roll back: nothing saved, no audit log
					return importErr
				}
				m := map[string]string{}
				for k, v := range req.Mapping {
					if v != "" {
						m[k] = v
					}
				}
				m["\x00key"] = req.KeyColumn
				var headers []string
				for _, h := range rows[0] {
					headers = append(headers, model.Trim(h))
				}
				if err := tx.SetMapping(importer.MappingKey(req.Target, headers), m); err != nil {
					return err
				}
				if err := tx.AddImport(model.ImportLog{
					Time: now, File: up.Filename, Sheet: req.Sheet, Source: req.Source, Target: req.Target,
					New: res.New, Changed: res.Changed, Unchanged: res.Unchanged, Errors: res.Errors, Conflicts: len(res.Conflicts),
					User: act.UserID,
				}); err != nil {
					return err
				}
				return act.Log(tx, "import", accounts.ImportObject(up.Filename, req.Sheet),
					importer.Detail(req.Target, req.Source, oldPrio, existed, req.Priority, res))
			}
			var err error
			if commit {
				err = sv.data(r).Update(work)
			} else {
				err = sv.data(r).Preview(work)
			}
			if importErr != nil {
				failErr(w, r, 400, importErr)
				return
			}
			if err != nil {
				failSave(w, r, err)
				return
			}
			res.Normalize()
			writeJSON(w, 200, res)
		}
	}
	batch := func(commit bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var req importer.BatchRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				failErr(w, r, 400, err)
				return
			}
			req.Lang = requestLang(r)
			up := sv.upload(r, req.UploadID)
			if up == nil {
				sv.uploadGone(w, r)
				return
			}
			if len(req.Items) == 0 {
				failMsg(w, r, 400, "err.upload.no_sheet")
				return
			}
			if model.Trim(req.Source) == "" {
				failMsg(w, r, 400, "err.import.source_missing")
				return
			}
			if req.Priority < 1 || req.Priority > 100 {
				req.Priority = 50
			}
			act := actorOf(r)
			req.MayDecide = accounts.Allowed(requestUser(r), accounts.ActDecide, nil)
			var res importer.BatchResult
			var importErr error
			work := func(tx store.DataTx) error {
				if err := keepPriority(tx, requestUser(r), req.Source, &req.Priority); err != nil {
					return err
				}
				res, importErr = importer.ApplyBatch(tx, req, up.Filename, up.Sheets, act, commit)
				return importErr
			}
			var err error
			if commit {
				err = sv.data(r).Update(work)
			} else {
				err = sv.data(r).Preview(work)
			}
			if importErr != nil {
				failErr(w, r, 400, importErr)
				return
			}
			if err != nil {
				failSave(w, r, err)
				return
			}
			writeJSON(w, 200, res)
		}
	}
	mux.HandleFunc("POST /api/import/batch/preview", batch(false))
	mux.HandleFunc("POST /api/import/batch/commit", batch(true))
	mux.HandleFunc("POST /api/import/preview", run(false))
	mux.HandleFunc("POST /api/import/commit", run(true))
	return mux
}

// gapParams reads the reference date (date, default today) and the lead time in months
// (lead, 1 to 60, default 12) for gap analysis and marks.
func gapParams(w http.ResponseWriter, r *http.Request) (date string, lead int, ok bool) {
	lead = 12
	if s := r.URL.Query().Get("lead"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 60 {
			failMsg(w, r, 400, "err.gaps.lead_range")
			return "", 0, false
		}
		lead = n
	}
	date = r.URL.Query().Get("date")
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	return date, lead, true
}

// upload returns the uploaded file if it belongs to the logged-in account.
func (sv *Server) upload(r *http.Request, id string) *Upload {
	return sv.uploadStore().get(id, requestUser(r).ID, requestTenant(r))
}

// ---------------------------------------------------------------------------
// View for the UI (/api/state)
// ---------------------------------------------------------------------------

// AttrView is the resolved value of an attribute with its origin and the other values.
type AttrView struct {
	V      string            `json:"v"`
	Src    string            `json:"src"`
	At     time.Time         `json:"at"`               // time of the delivery of the resolved value
	By     string            `json:"by,omitempty"`     // who wrote the resolved value (display name)
	Via    string            `json:"via,omitempty"`    // viaDelivery: delivered via the API
	Manual bool              `json:"manual,omitempty"` // there is a manual value (resolved or not)
	Alt    []model.ValueView `json:"alt,omitempty"`
}

// ElementView is an element in /api/state.
type ElementView struct {
	Key   string              `json:"key"`
	Type  string              `json:"type"`
	Attrs map[string]AttrView `json:"attrs"`
	// Locked: date fields where a manual value would not apply, because a
	// source with higher priority delivers one (the lock in the roadmap). The
	// UI only looks it up.
	Locked map[string]LockView `json:"locked,omitempty"`
	// DatesSwapped: the resolved start lies after the resolved end (old data
	// or a changed priority); the roadmap shows a note.
	DatesSwapped bool `json:"datesSwapped,omitempty"`
}

// LockView names the source that takes precedence over a manual value.
type LockView struct {
	Source   string `json:"source"`
	Priority int    `json:"priority"`
}

// lockedDates returns the date fields of e where a manual value would not apply.
func lockedDates(prio map[string]int, e *model.Element) map[string]LockView {
	var out map[string]LockView
	for _, attr := range []string{model.AttrStartDate, model.AttrEndDate} {
		if src, p, ok := model.ManualOverruled(prio, e.Attrs[attr]); ok {
			if out == nil {
				out = map[string]LockView{}
			}
			out[attr] = LockView{Source: src, Priority: p}
		}
	}
	return out
}

// RelationView is a relationship in /api/state.
type RelationView struct {
	ID    string              `json:"id"`
	Type  string              `json:"type"`
	From  string              `json:"from"`
	To    string              `json:"to"`
	Attrs map[string]AttrView `json:"attrs"`
}

// StateRelType is a relation type in /api/state: the model entry plus its
// impact for the relationship dialog and the type that makes it a planning
// hint (analysis.DialogImpact, analysis.PlanningOnlyWith), so the UI explains
// consequences without its own rule.
type StateRelType struct {
	model.RelType
	Impact       string `json:"impact"`
	PlanningWith string `json:"planningWith,omitempty"`
}

// mainAttrs builds the most important fields per type for /api/state.
func mainAttrs() map[string][]string {
	out := map[string][]string{}
	for _, td := range model.Types {
		out[td.ID] = model.MainAttrs(td.ID)
	}
	return out
}

// stateRelTypes builds the relation types for /api/state.
func stateRelTypes() []StateRelType {
	out := make([]StateRelType, 0, len(model.RelTypes))
	for _, rt := range model.RelTypes {
		out = append(out, StateRelType{RelType: rt, Impact: analysis.DialogImpact(rt.Name), PlanningWith: analysis.PlanningOnlyWith(rt.Name)})
	}
	return out
}

// StateView is the response of GET /api/state.
type StateView struct {
	Elements  []ElementView        `json:"elements"`
	Relations []RelationView       `json:"relations"`
	Types     []model.TypeDef      `json:"types"`
	RelTypes  []StateRelType       `json:"relTypes"`
	RelAttrs  []model.AttrDef      `json:"relAttrs"`
	Targets   []model.ImportTarget `json:"targets"`
	Sources   map[string]int       `json:"sources"`
	Imports   []ImportLogView      `json:"imports"`
	DataFile  string               `json:"dataFile"`
	// location, operating mode and protection need per key (derive.go); the
	// UI does not compute them itself
	Derived map[string]*analysis.DerivedAttrs `json:"derived"`
	// marks of the map per key (gaps.go, mapMarks): end of support,
	// need for action, gaps; same computation as the gap analysis
	Marks map[string]*analysis.Marks `json:"marks"`
	// 'Maintaining accounts' per key, direct and inherited (maintainers.go); Mine:
	// what the logged-in maintainer may change (key -> Via), otherwise empty
	Maintainers map[string][]maintenance.MaintainerView `json:"maintainers"`
	Mine        map[string]string                       `json:"mine"`
	// plan states, sorted by date and name, never null
	Plans []maintenance.PlanView `json:"plans"`
	// element types whose gaps offer 'Create initiative for this gap'
	// (maintenance.GapInitiativeTypes); the UI only looks them up
	GapInitiativeTypes []string `json:"gapInitiativeTypes"`
	// GapKindsWithoutInitiative: gap kinds without that button.
	GapKindsWithoutInitiative []string `json:"gapKindsWithoutInitiative"`
	// MainAttrs: the most important fields per element type for the side panel
	// (model.MainAttrs); the UI only looks them up
	MainAttrs map[string][]string `json:"mainAttrs"`
	// PortfolioTypes: element types with a portfolio assessment
	// (model.PortfolioTypes); the UI shows its area only at these
	PortfolioTypes []string `json:"portfolioTypes"`
	// PortfolioFields: layout of the portfolio matrix (analysis.PortfolioFields)
	PortfolioFields []analysis.PortfolioField `json:"portfolioFields"`
	// Limits of the number fields by field name (importer.IntRange), the
	// same as the check on saving; fields without a limit are missing
	Limits map[string]NumberLimit `json:"limits"`
	// keys of the model with English names (modelKeys): the UI compares only
	// with Keys; it fetches the texts via GET /api/texts.
	Keys map[string]map[string]string `json:"keys"`
}

// NumberLimit is the range of a number field; Max is missing without an upper limit.
type NumberLimit struct {
	Min int `json:"min"`
	Max int `json:"max,omitempty"`
}

// numberLimits builds the limits of all number fields for /api/state.
func numberLimits() map[string]NumberLimit {
	out := map[string]NumberLimit{}
	for _, td := range model.Types {
		for _, ad := range td.Attrs {
			if lo, hi := importer.IntRange(ad.Name); ad.Kind == "int" && lo > 0 {
				out[ad.Name] = NumberLimit{lo, hi}
			}
		}
	}
	return out
}

// ImportLogView is an entry in the import log with the person's name.
type ImportLogView struct {
	model.ImportLog
	UserName string `json:"userName,omitempty"`
}

func attrViews(prio map[string]int, names map[string]string, m map[string][]model.Value) map[string]AttrView {
	out := make(map[string]AttrView, len(m))
	for name, vals := range m {
		if w, alt, ok := model.Resolve(prio, vals); ok {
			av := AttrView{V: w.V, Src: w.Source, Via: w.Via, Alt: alt}
			by := map[string]string{} // source -> person; one value per source
			for _, x := range vals {
				by[x.Source] = names[x.By]
				if x.Source == w.Source {
					av.At, av.By = x.At, names[x.By]
				}
				if x.Source == model.ManualSource {
					av.Manual = true
				}
			}
			for i := range av.Alt {
				av.Alt[i].By = by[av.Alt[i].Source]
			}
			out[name] = av
		}
	}
	return out
}

// buildView assembles the data for the UI; display texts
// (type names, reasons) in the language lng.
func buildView(tx store.DataTx, location, lng string) (StateView, error) {
	prio, err := tx.Sources()
	if err != nil {
		return StateView{}, err
	}
	imports, err := tx.Imports()
	if err != nil {
		return StateView{}, err
	}
	els, err := tx.Elements()
	if err != nil {
		return StateView{}, err
	}
	rels, err := tx.Relations()
	if err != nil {
		return StateView{}, err
	}
	names, err := accounts.UserNames(tx, lng)
	if err != nil {
		return StateView{}, err
	}
	v := StateView{Types: model.TypesIn(lng), RelTypes: stateRelTypes(), RelAttrs: model.RelAttrs, Targets: model.ImportTargets(lng), Sources: prio, DataFile: location, GapInitiativeTypes: maintenance.GapInitiativeTypes(), GapKindsWithoutInitiative: maintenance.GapKindsWithoutInitiative(), MainAttrs: mainAttrs(),
		PortfolioTypes: model.PortfolioTypes, PortfolioFields: analysis.PortfolioFields(), Limits: numberLimits()}
	if v.Plans, err = maintenance.PlanViews(tx, names); err != nil {
		return StateView{}, err
	}
	v.Imports = []ImportLogView{}
	for _, l := range imports {
		v.Imports = append(v.Imports, ImportLogView{ImportLog: l, UserName: names[l.User]})
	}
	sort.Slice(els, func(i, j int) bool { return els[i].Key < els[j].Key })
	v.Elements = []ElementView{}
	for _, e := range els {
		v.Elements = append(v.Elements, ElementView{Key: e.Key, Type: e.Type, Attrs: attrViews(prio, names, e.Attrs), Locked: lockedDates(prio, e),
			DatesSwapped: model.DatesSwapped(prio, e)})
	}
	v.Relations = []RelationView{}
	for _, r := range rels {
		v.Relations = append(v.Relations, RelationView{ID: r.ID, Type: r.Type, From: r.From, To: r.To, Attrs: attrViews(prio, names, r.Attrs)})
	}
	v.Derived = analysis.DeriveAttrs(lng, prio, els, rels)
	v.Keys = model.Keys()
	return v, nil
}
