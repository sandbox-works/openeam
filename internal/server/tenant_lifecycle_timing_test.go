package server

import (
	"flag"
	"fmt"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

var lifecycleTiming = flag.Bool("lifecycle-timing", false, "measure reset and templates of a tenant")

// TestLifecycleTiming measures, without limits, how long making a template
// from a tenant and resetting the tenant (empty and to that template, each
// with the backup before) take for an empty tenant, Nordwind with
// organisation units and stakeholders and a large landscape
// (developer documentation, measured values of the multi-tenant mode).
// Only with -args -lifecycle-timing.
func TestLifecycleTiming(t *testing.T) {
	if !*lifecycleTiming {
		t.Skip("only with -args -lifecycle-timing")
	}
	m := newMultiSQLite(t)
	testkit.Update(t, m.central, func(tx store.Tx) error {
		for _, n := range []string{"Gross"} {
			if _, err := accounts.CreateTenant(tx, "", n, "", testkit.Now); err != nil {
				return err
			}
		}
		return nil
	})
	fill := map[int64]func(r store.Repository){
		1: func(store.Repository) {},
		2: func(r store.Repository) { testkit.FullImportInto(t, r); testkit.FBImport(t, r); testkit.SHImport(t, r) },
		3: func(r store.Repository) { largeLandscape(t, r, 10000) },
	}
	for n := int64(1); n <= 3; n++ {
		if err := m.pool.Repo(n, func(r store.Repository) error { fill[n](r); return nil }); err != nil {
			t.Fatal(err)
		}
		els := 0
		m.pool.Data(n).View(func(tx store.DataTx) error { e, _ := tx.Elements(); els = len(e); return nil })
		name := fmt.Sprintf("probe-%d", n)
		start := time.Now()
		info, err := m.pool.MakeTemplate(n, name)
		if err != nil {
			t.Fatal(err)
		}
		tm := time.Since(start)
		start = time.Now()
		re, err := m.pool.Reset(n, "", time.Now(), 5*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		te := time.Since(start)
		start = time.Now()
		if _, err := m.pool.Reset(n, info.Name, time.Now(), 5*time.Second); err != nil {
			t.Fatal(err)
		}
		tt := time.Since(start)
		t.Logf("tenant %d: %d elements; template %v, %d KB; reset empty %v (backup %d KB); reset to the template %v",
			n, els, tm.Round(time.Millisecond), info.Size/1024, te.Round(time.Millisecond), re.Backup.Size/1024, tt.Round(time.Millisecond))
	}
}
