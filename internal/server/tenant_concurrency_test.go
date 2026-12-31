package server

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
)

// TestTenantsConcurrently: 40 writing and 40 reading requests from A and as
// many from B at the same time, with the pool limited to one open file, so
// that the files are closed and opened again all the time. Afterwards each
// tenant holds exactly its own 40 elements and no read answer showed the other
// tenant. Runs without -race as well; with -race it also finds data races.
func TestTenantsConcurrently(t *testing.T) {
	const n = 40
	m := newMultiWith(t, 1, nil)
	m.person(t, "anna", model.RoleReader, map[int64]string{1: model.RoleArchitect})
	m.person(t, "beate", model.RoleReader, map[int64]string{2: model.RoleArchitect})
	ha, _ := m.login(t, "anna", 1)
	hb, _ := m.login(t, "beate", 2)
	type side struct {
		h          func(method, path, body string) (int, string)
		own, other string
		first      int
	}
	sides := []side{
		{own: "ALPHA", other: "BETA", first: 100},
		{own: "BETA", other: "ALPHA", first: 200},
	}
	handlers := []func(method, path, body string) (int, string){
		func(method, path, body string) (int, string) {
			r := call(ha, method, path, body, nil)
			return r.Code, r.Body.String()
		},
		func(method, path, body string) (int, string) {
			r := call(hb, method, path, body, nil)
			return r.Code, r.Body.String()
		},
	}
	var wg sync.WaitGroup
	errs := make(chan string, 4*n)
	for s := range sides {
		sides[s].h = handlers[s]
		for i := 0; i < n; i++ {
			wg.Add(2)
			go func(sd side, i int) {
				defer wg.Done()
				key := fmt.Sprintf("A-%d", sd.first+i)
				if code, body := sd.h("POST", "/api/manual/element", `{"type":"`+model.TypeApplication+`","key":"`+key+`","name":"`+sd.own+`-`+key+`"}`); code != 200 {
					errs <- fmt.Sprintf("%s writes %s: %d %.120s", sd.own, key, code, body)
				}
			}(sides[s], i)
			go func(sd side) {
				defer wg.Done()
				code, body := sd.h("GET", "/api/state", "")
				if code != 200 {
					errs <- fmt.Sprintf("%s reads: %d %.120s", sd.own, code, body)
				}
				if strings.Contains(body, sd.other+"-") {
					errs <- fmt.Sprintf("%s reads an element of %s", sd.own, sd.other)
				}
			}(sides[s])
		}
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
	for tn, sd := range map[int64]side{1: sides[0], 2: sides[1]} {
		m.pool.Data(tn).View(func(tx store.DataTx) error {
			es, err := tx.Elements()
			if err != nil {
				t.Fatal(err)
			}
			own := 0
			for _, e := range es {
				name := ""
				if v := e.Attrs[model.AttrName]; len(v) > 0 {
					name = v[0].V
				}
				switch {
				case strings.HasPrefix(name, sd.own+"-"):
					own++
				case strings.HasPrefix(name, sd.other+"-"):
					t.Errorf("tenant %d holds %s of the other tenant", tn, e.Key)
				}
			}
			if own != n || len(es) != n {
				t.Errorf("tenant %d: %d own elements, %d in all, want %d", tn, own, len(es), n)
			}
			return nil
		})
	}
	if c := m.pool.OpenCount(); c > 1 {
		t.Errorf("%d files open, limit 1", c)
	}
}
