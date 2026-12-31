package server

// Bulk export of all tenants: the administration of the program writes one ZIP
// file with the Excel export of every tenant into the folder exports of the
// data folder (store.TenantFiles.ExportDir), never as a download: the
// administrator of the program does not get the business data of the tenants
// into the browser. One run at a time; a size limit and a time limit; a tenant
// that is locked, busy or without a file is left out and named in the answer.
// Every tenant exported gets an entry in its audit log, the run one in the
// system log. The file holds no accounts, keys or passwords. An archived
// tenant is exported from a copy of its file, without an entry in its log;
// deleted tenants are left out. Only the newest keepExports bulk exports stay.

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/oplog"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// bulkLimits are the limits of a bulk export; zero values mean the
// defaults (defaultBulkLimits). Tests lower them.
type bulkLimits struct {
	size int64         // the largest ZIP file
	time time.Duration // the longest run (below the write timeout of the server)
	wait time.Duration // how long to wait for a tenant with a running job
}

var defaultBulkLimits = bulkLimits{size: 2 << 30, time: 90 * time.Second, wait: 10 * time.Second}

// bulkLimitsOf returns the limits of sv with the defaults filled in.
func (sv *Server) bulkLimitsOf() bulkLimits {
	l := sv.bulkLim
	if l.size <= 0 {
		l.size = defaultBulkLimits.size
	}
	if l.time <= 0 {
		l.time = defaultBulkLimits.time
	}
	if l.wait <= 0 {
		l.wait = defaultBulkLimits.wait
	}
	return l
}

// bulkSkip is a tenant left out of a bulk export, with the reason as text.
type bulkSkip struct {
	Tenant int64  `json:"tenant"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// bulkResult is the answer of a bulk export: the name of the file in the
// folder exports (no path), its size, the numbers and the tenants left out.
type bulkResult struct {
	File      string     `json:"file"`
	Folder    string     `json:"folder"`
	Size      int64      `json:"size"`
	Tenants   int        `json:"tenants"`
	Elements  int        `json:"elements"`
	Relations int        `json:"relations"`
	Skipped   []bulkSkip `json:"skipped"`
	// Removed are the older bulk exports removed after this one (keepExports)
	Removed []string `json:"removed"`
}

// errBulkAbort is a bulk export stopped as a whole, with its text.
type errBulkAbort struct{ msg lang.Msg }

func (e *errBulkAbort) Error() string { return e.msg.In(lang.Default) }

// countWriter counts the bytes written through it.
type countWriter struct {
	w io.Writer
	n int64
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// bulkEntryName returns the name of the file of tenant n in the ZIP file
// (store.TenantFileLabel with .xlsx).
func bulkEntryName(n int64, name string) string { return store.TenantFileLabel(n, name) + ".xlsx" }

// keepExports is the number of bulk exports kept in the folder exports; the
// oldest go after a new one is written. Backups are not touched.
const keepExports = 5

// startBulk marks the bulk export as running; false if it runs already.
func (sv *Server) startBulk() (done func(), ok bool) {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if sv.bulk {
		return nil, false
	}
	sv.bulk = true
	return func() {
		sv.mu.Lock()
		sv.bulk = false
		sv.mu.Unlock()
	}, true
}

// waitJob waits up to d for the job lock of tenant n.
func (sv *Server) waitJob(n int64, d time.Duration) (func(), bool) {
	until := time.Now().Add(d)
	for {
		if done, ok := sv.startJob(n); ok {
			return done, true
		}
		if time.Now().After(until) {
			return nil, false
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// bulkExportRoutes is POST /api/tenants/export-all (systemRoutes; 400 in
// single mode).
func (sv *Server) bulkExportRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/tenants/export-all", func(w http.ResponseWriter, r *http.Request) {
		if sv.singleModeRefused(w, r) {
			return
		}
		done, ok := sv.startBulk()
		if !ok {
			jobBusy(w, r)
			return
		}
		defer done()
		res, logs, err := sv.bulkExport(r, time.Now())
		var ab *errBulkAbort
		switch {
		case errors.As(err, &ab):
			fail(w, 409, ab.msg.In(requestLang(r)))
			return
		case err != nil:
			oplog.UIError.Log("method", r.Method, "path", r.URL.Path, "status", 500, "error", err)
			fail(w, 500, lang.T(requestLang(r), "err.export_all.failed"))
			return
		}
		for _, l := range logs {
			sv.logInTenant(r, l.n, "export", res.File, l.msg)
		}
		gone, err := sv.tenants.PruneExports(keepExports, res.File)
		if err != nil { // the new export is there; only the old ones stay
			oplog.UIError.Log("method", r.Method, "path", r.URL.Path, "status", 200, "error", err)
		}
		res.Removed = gone
		parts := []lang.Msg{lang.NewMsg("audit.export_all", "file", res.File, "n", res.Tenants, "kb", kb(res.Size))}
		if len(res.Skipped) > 0 {
			names := make([]lang.Arg, len(res.Skipped))
			for i, s := range res.Skipped {
				names[i] = lang.QuoteArg(s.Name)
			}
			parts = append(parts, lang.NewMsg("audit.export_all_skipped", "n", len(names), "names", lang.ListArg(names)))
		}
		if len(gone) > 0 {
			names := make([]lang.Arg, len(gone))
			for i, g := range gone {
				names[i] = lang.Arg{V: g}
			}
			parts = append(parts, lang.NewMsg("audit.export_pruned", "n", len(gone), "names", lang.ListArg(names)))
		}
		sv.logCentral(r, "export", lang.T(lang.Default, "audit.object.tenants"), accounts.AuditDetails(parts))
		writeJSON(w, 200, res)
	})
}

// bulkTenantLog is an entry for the audit log of a tenant, written once the
// whole bulk export is done.
type bulkTenantLog struct {
	n   int64
	msg lang.Msg
}

// bulkExport writes the ZIP file of all tenants. On an error the file is
// removed and nothing is logged.
func (sv *Server) bulkExport(r *http.Request, now time.Time) (bulkResult, []bulkTenantLog, error) {
	res := bulkResult{Folder: store.ExportDirName, Skipped: []bulkSkip{}, Removed: []string{}}
	lim := sv.bulkLimitsOf()
	lng := requestLang(r)
	var ts []*model.Tenant
	if err := sv.accounts().View(func(tx store.AccountTx) (err error) {
		ts, err = tx.Tenants()
		return err
	}); err != nil {
		return res, nil, err
	}
	slices.SortFunc(ts, func(a, b *model.Tenant) int { return int(a.ID - b.ID) })
	dir := sv.tenants.ExportDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return res, nil, err
	}
	var f *os.File
	var path string
	for i := 1; ; i++ { // never overwrite: a second run in the same second gets -2
		res.File = "openeam-export-" + now.Format("2006-01-02-150405")
		if i > 1 {
			res.File += fmt.Sprintf("-%d", i)
		}
		res.File += ".zip"
		path = filepath.Join(dir, res.File)
		var err error
		f, err = os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			break
		}
		if !errors.Is(err, os.ErrExist) || i >= 100 {
			return res, nil, err
		}
	}
	ok := false
	defer func() {
		if !ok {
			f.Close()
			os.Remove(path)
		}
	}()
	cw := &countWriter{w: f}
	zw := zip.NewWriter(cw)
	var logs []bulkTenantLog
	skip := func(t *model.Tenant, key string) {
		res.Skipped = append(res.Skipped, bulkSkip{Tenant: t.ID, Name: t.Name, Reason: lang.T(lng, key)})
	}
	for _, t := range ts {
		if t.Status == model.TenantDeleted {
			continue
		}
		if time.Since(now) > lim.time {
			return res, nil, &errBulkAbort{lang.NewMsg("err.export_all.too_long", "seconds", int(lim.time.Seconds()))}
		}
		if !sv.tenants.HasFile(t.ID) {
			skip(t, "export_all.skip.no_file")
			continue
		}
		done, free := sv.waitJob(t.ID, lim.wait)
		if !free {
			skip(t, "export_all.skip.busy")
			continue
		}
		var data []byte
		var st importer.ExportStats
		var err error
		archived := false
		if err = sv.accounts().View(func(tx store.AccountTx) error { // the status under the job lock
			now, err := tx.Tenant(t.ID)
			archived = now != nil && now.Status != model.TenantActive
			return err
		}); err == nil {
			if archived { // from a copy: the file of an archived tenant stays as it is
				err = sv.tenants.ReadArchived(t.ID, func(d store.DataStore) (err error) {
					data, st, err = sv.buildExport(d, "#bulk-export", lng)
					return err
				})
			} else {
				data, st, err = sv.buildExport(sv.tenantData(t.ID), "#bulk-export", lng)
			}
		}
		done()
		var le *importer.LimitError
		var ue *uploadError
		switch {
		case errors.As(err, &le):
			skip(t, "export_all.skip.too_large")
			continue
		case errors.As(err, &ue):
			skip(t, "export_all.skip.memory")
			continue
		case unavailableErr(err):
			skip(t, "export_all.skip.locked")
			continue
		case err != nil:
			oplog.ExportSkipped.Log("tenant", t.ID, "error", err)
			skip(t, "export_all.skip.failed")
			continue
		}
		if cw.n+int64(len(data)) > lim.size {
			return res, nil, &errBulkAbort{lang.NewMsg("err.export_all.too_large", "mb", lim.size>>20)}
		}
		zf, err := zw.CreateHeader(&zip.FileHeader{Name: bulkEntryName(t.ID, t.Name), Method: zip.Store, Modified: now})
		if err != nil {
			return res, nil, err
		}
		if _, err := zf.Write(data); err != nil {
			return res, nil, err
		}
		res.Tenants++
		res.Elements += st.Elements
		res.Relations += st.Relations
		if archived {
			continue
		}
		logs = append(logs, bulkTenantLog{t.ID, lang.NewMsg("audit.export_by_admin", "elements", st.Elements, "relations", st.Relations, "file", res.File)})
	}
	if res.Tenants == 0 {
		return res, nil, &errBulkAbort{lang.NewMsg("err.export_all.nothing")}
	}
	if err := zw.Close(); err != nil {
		return res, nil, err
	}
	if err := f.Sync(); err != nil {
		return res, nil, err
	}
	if err := f.Close(); err != nil {
		return res, nil, err
	}
	ok = true
	res.Size = cw.n
	return res, logs, nil
}
