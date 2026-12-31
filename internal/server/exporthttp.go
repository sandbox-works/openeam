package server

// Excel export of the own tenant: GET /api/export for every member who may
// read the tenant (right export); in single mode the whole landscape. The
// tenant comes only from the session; the file holds only the business data of
// that tenant, no accounts, keys or passwords. Memory is reserved like for
// uploads; at most one run per tenant at a time.

import (
	"errors"
	"net/http"
	"time"

	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// xlsxType is the content type of an Excel file.
const xlsxType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

func (sv *Server) exportRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/export", func(w http.ResponseWriter, r *http.Request) {
		n := requestTenant(r) // 0 in single mode
		done, ok := sv.startJob(n)
		if !ok {
			jobBusy(w, r)
			return
		}
		defer done()
		lng := requestLang(r)
		data, st, ok := sv.exportOf(w, r, sv.data(r), requestUser(r).ID, lng)
		if !ok {
			return
		}
		now := time.Now()
		msg := lang.NewMsg("audit.export", "elements", st.Elements, "relations", st.Relations)
		if err := sv.data(r).Update(func(tx store.DataTx) error {
			return actorOf(r).Log(tx, "export", lang.T(lang.Default, "audit.object.excel"), msg)
		}); err != nil {
			failErr(w, r, 500, err)
			return
		}
		if sv.Multi() {
			if name, err := sv.tenantName(n); err == nil {
				sv.logCentral(r, "export", name, msg)
			}
		}
		w.Header().Set("Content-Type", xlsxType)
		w.Header().Set("Content-Disposition", `attachment; filename="`+exportFileName(st.Lang, now)+`"`)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	})
}

// exportFileName returns the file name of an export: no path and no name
// of a tenant, only the date.
func exportFileName(lng string, now time.Time) string {
	return lang.Tr(lng, "export.file", "date", now.Format("2006-01-02"))
}

// exportOf builds the export of ds in the language lng (buildExport); on
// false it has answered (429 or 413 with the text, 503 for a locked tenant).
func (sv *Server) exportOf(w http.ResponseWriter, r *http.Request, ds store.DataStore, account, lng string) ([]byte, importer.ExportStats, bool) {
	data, st, err := sv.buildExport(ds, account, lng)
	var le *importer.LimitError
	switch {
	case err == nil:
		return data, st, true
	case writeUploadError(w, r, err):
	case errors.As(err, &le):
		fail(w, 413, le.Message().In(lng))
	default:
		failErr(w, r, 500, err)
	}
	return nil, st, false
}

// buildExport builds the export of ds in the language lng with the memory
// of account reserved in the store of the uploads (an *uploadError if it
// is not free, a *importer.LimitError beyond the limits of the import).
func (sv *Server) buildExport(ds store.DataStore, account, lng string) ([]byte, importer.ExportStats, error) {
	var st importer.ExportStats
	slot, err := sv.uploadStore().begin(account)
	if err != nil {
		return nil, st, err
	}
	defer slot.done()
	var data []byte
	err = ds.View(func(tx store.DataTx) error {
		n, err := tx.ElementCount()
		if err != nil {
			return err
		}
		rels, err := tx.Relations()
		if err != nil {
			return err
		}
		if err := slot.hold(importer.ExportSize(n, len(rels))); err != nil {
			return err
		}
		data, st, err = importer.Export(tx, lng, time.Now())
		return err
	})
	return data, st, err
}
