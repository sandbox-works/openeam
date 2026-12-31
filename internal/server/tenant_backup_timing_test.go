package server

import (
	"encoding/json"
	"flag"
	"fmt"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

var backupTiming = flag.Bool("backup-timing", false, "measure backup, export and bulk export")

// largeLandscape fills r with n applications, n/2 capabilities and n/2 IT
// systems with six fields each, every application supporting two
// capabilities and running on one IT system (2n elements, 3n relations).
func largeLandscape(t *testing.T, r store.Repository, n int) {
	t.Helper()
	at := time.Now()
	v := func(s string) []model.Value { return []model.Value{{V: s, Source: "excel", At: at}} }
	testkit.Update(t, r, func(tx store.Tx) error {
		if err := tx.SetSource("excel", 50); err != nil {
			return err
		}
		put := func(key, typ string, i int) error {
			return tx.PutElement(&model.Element{Key: key, Type: typ, Attrs: map[string][]model.Value{
				model.AttrName: v(fmt.Sprintf("%s Nummer %d", typ, i)), model.AttrDescription: v("Eine Beschreibung mit etwas Text, wie sie in echten Daten vorkommt."),
				model.AttrVendor: v("Hersteller GmbH"), model.AttrResponsible: v("IT-Betrieb"), model.AttrLifecycleStatus: v(model.LifecycleActive),
				model.AttrValidFrom: v("2024-01-01")}})
		}
		for i := range n / 2 {
			if err := put(fmt.Sprintf("F-%05d", i), model.TypeCapability, i); err != nil {
				return err
			}
			if err := put(fmt.Sprintf("I-%05d", i), model.TypeITSystem, i); err != nil {
				return err
			}
		}
		for i := range n {
			a := fmt.Sprintf("A-%05d", i)
			if err := put(a, model.TypeApplication, i); err != nil {
				return err
			}
			for _, rel := range []struct{ typ, to string }{
				{model.RelSupports, fmt.Sprintf("F-%05d", i%(n/2))}, {model.RelSupports, fmt.Sprintf("F-%05d", (i+1)%(n/2))},
				{model.RelRunsOn, fmt.Sprintf("I-%05d", i%(n/2))},
			} {
				if err := tx.PutRelation(&model.Relation{ID: rel.typ + "|" + a + "|" + rel.to, Type: rel.typ, From: a, To: rel.to,
					Attrs: map[string][]model.Value{}, CreatedBySource: "excel"}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// TestBackupExportTiming measures backup and Excel export of one tenant
// (empty, Nordwind with additions, a large landscape) and the bulk export of
// 20 and 100 tenants with Nordwind. Only with -backup-timing; the numbers go
// into the developer documentation.
func TestBackupExportTiming(t *testing.T) {
	if !*backupTiming {
		t.Skip("only with -args -backup-timing")
	}
	m := newMultiSQLite(t)
	fill := map[int64]func(r store.Repository){
		1: func(store.Repository) {},
		2: func(r store.Repository) { testkit.FullImportInto(t, r); testkit.FBImport(t, r); testkit.SHImport(t, r) },
	}
	testkit.Update(t, m.central, func(tx store.Tx) error {
		for _, n := range []string{"Gross"} {
			if _, err := accounts.CreateTenant(tx, "", n, "", testkit.Now); err != nil {
				return err
			}
		}
		return nil
	})
	fill[3] = func(r store.Repository) { largeLandscape(t, r, 10000) }
	for n := int64(1); n <= 3; n++ {
		if err := m.pool.Repo(n, func(r store.Repository) error { fill[n](r); return nil }); err != nil {
			t.Fatal(err)
		}
		els, rels := 0, 0
		m.pool.Data(n).View(func(tx store.DataTx) error {
			e, _ := tx.Elements()
			r, _ := tx.Relations()
			els, rels = len(e), len(r)
			return nil
		})
		start := time.Now()
		b, err := m.pool.Backup(n, false, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		tb := time.Since(start)
		var data []byte
		runtime.GC()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		stop, peak := make(chan struct{}), make(chan uint64)
		go func() { // the highest heap in use above the start while the export runs
			var top uint64
			var ms runtime.MemStats
			for {
				runtime.ReadMemStats(&ms)
				if ms.HeapInuse > before.HeapInuse {
					top = max(top, ms.HeapInuse-before.HeapInuse)
				}
				select {
				case <-stop:
					peak <- top
					return
				case <-time.After(2 * time.Millisecond):
				}
			}
		}()
		start = time.Now()
		m.pool.Data(n).View(func(tx store.DataTx) (err error) { data, _, err = importer.Export(tx, "de", time.Now()); return err })
		te := time.Since(start)
		close(stop)
		top := <-peak
		runtime.ReadMemStats(&after)
		t.Logf("tenant %d: %d elements, %d relations; backup %v, %d KB; export %v, %d KB, allocated %d KB, peak heap %d KB, estimate %d KB",
			n, els, rels, tb.Round(time.Millisecond), b.Size/1024, te.Round(time.Millisecond), len(data)/1024,
			(after.TotalAlloc-before.TotalAlloc)/1024, top/1024, importer.ExportSize(els, rels)/1024)
	}
	for _, count := range []int{20, 100} {
		mb := newMultiSQLite(t)
		tpl := filepath.Join(mb.dir, store.TemplateDirName, "nordwind.db")
		r := testkit.OpenSQLite(t, tpl)
		testkit.FullImportInto(t, r)
		testkit.FBImport(t, r)
		testkit.SHImport(t, r)
		r.Close()
		for i := 3; i <= count; i++ {
			var id int64
			testkit.Update(t, mb.central, func(tx store.Tx) error {
				tn, err := accounts.CreateTenant(tx, "", fmt.Sprintf("Firma %d", i), "", testkit.Now)
				id = tn.ID
				return err
			})
			if err := mb.pool.CreateFromTemplate(id, "nordwind.db"); err != nil {
				t.Fatal(err)
			}
		}
		mb.person(t, "sysmess", model.RoleAdmin, nil)
		sys, _ := mb.login(t, "sysmess", 0)
		start := time.Now()
		rec := call(sys, "POST", "/api/tenants/export-all", "", nil)
		d := time.Since(start)
		var res bulkResult
		json.Unmarshal(rec.Body.Bytes(), &res)
		t.Logf("bulk export of %d tenants: %d, %d exported, %d left out, %v, %d KB", count, rec.Code, res.Tenants, len(res.Skipped), d.Round(time.Millisecond), res.Size/1024)
	}
}
