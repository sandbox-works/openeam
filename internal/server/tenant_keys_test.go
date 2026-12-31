package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// keyEnv is a multi-tenant server with tenants 1..tenants, a system
// administrator who is administrator in all of them, services service
// accounts and one delivery key per service account and tenant.
type keyEnv struct {
	*multiEnv
	chef     http.Handler
	tenants  int
	services []string                 // IDs of the service accounts
	keys     map[[2]int]tenantTestKey // [service, tenant] -> key
}

type tenantTestKey struct{ id, raw string }

func newKeyEnv(t *testing.T, tenants, services, limit int) *keyEnv {
	t.Helper()
	e := &keyEnv{multiEnv: newMultiWith(t, limit, nil), tenants: tenants, keys: map[[2]int]tenantTestKey{}}
	testkit.Update(t, e.central, func(tx store.Tx) error {
		for i := 3; i <= tenants; i++ {
			if _, err := accounts.CreateTenant(tx, "", fmt.Sprintf("Mandant %03d", i), "", testkit.Now); err != nil {
				return err
			}
		}
		return nil
	})
	member := map[int64]string{}
	for n := 1; n <= tenants; n++ {
		member[int64(n)] = model.RoleAdmin
	}
	e.person(t, "chef", model.RoleAdmin, member)
	e.chef, _ = e.login(t, "chef", 0)
	expires := time.Now().AddDate(0, 6, 0).Format("2006-01-02")
	for s := 0; s < services; s++ {
		rec := call(e.chef, "POST", "/api/service-accounts", fmt.Sprintf(`{"username":"dienst%d","displayName":"Dienst %d"}`, s, s), nil)
		var sa struct{ ID string }
		if json.Unmarshal(rec.Body.Bytes(), &sa); rec.Code != 200 {
			t.Fatalf("service account %d: %d %s", s, rec.Code, rec.Body.String())
		}
		e.services = append(e.services, sa.ID)
		for n := 1; n <= tenants; n++ {
			body := fmt.Sprintf(`{"userId":%q,"label":"L%d","role":"deliver","source":"quelle%d","priority":40,"expires":%q,"tenant":%d}`, sa.ID, n, s, expires, n)
			rec := call(e.chef, "POST", "/api/tokens", body, nil)
			var k struct{ ID, Key string }
			if json.Unmarshal(rec.Body.Bytes(), &k); rec.Code != 200 || k.Key == "" {
				t.Fatalf("key %d/%d: %d %s", s, n, rec.Code, rec.Body.String())
			}
			e.keys[[2]int{s, n}] = tenantTestKey{k.ID, k.Key}
		}
	}
	return e
}

// v1 calls /api/v1 with key k; prep may add more to the request.
func (e *keyEnv) v1(k tenantTestKey, method, path, body string, prep func(*http.Request)) (int, string) {
	rec := call(e.h, method, path, body, func(r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+k.raw)
		if prep != nil {
			prep(r)
		}
	})
	return rec.Code, rec.Body.String()
}

// deliver puts element key with the mark of service s and tenant n.
func (e *keyEnv) deliver(s, n int, key string) (int, string) {
	return e.v1(e.keys[[2]int{s, n}], "PUT", "/api/v1/elements/"+key,
		fmt.Sprintf(`{"type":"application","attrs":{"name":"T%03d-S%d-%s"}}`, n, s, key), nil)
}

// names returns the names of all elements of tenant n.
func (e *keyEnv) names(t *testing.T, n int) map[string]string {
	t.Helper()
	out := map[string]string{}
	if err := e.pool.Data(int64(n)).View(func(tx store.DataTx) error {
		es, err := tx.Elements()
		for _, el := range es {
			if v := el.Attrs[model.AttrName]; len(v) > 0 {
				out[el.Key] = v[0].V
			}
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

var tenantMark = regexp.MustCompile(`T(\d{3})-S\d`)

// TestDeliveryKeysManyTenants: many delivery keys in many tenants deliver and
// read at the same time, with the pool smaller than the number of tenants (run
// with -race). Every key writes and reads only in its own tenant; naming
// another tenant in parameter, header or body changes nothing, the check value
// of another tenant gives 409, and no answer shows a mark of another tenant.
// With -short 6 instead of 12 tenants, 2 instead of 3 services and a pool of 2
// instead of 4 files; every check stays.
func TestDeliveryKeysManyTenants(t *testing.T) {
	tenants, services, limit := 12, 3, 4
	if testing.Short() {
		tenants, services, limit = 6, 2, 2
	}
	const perKey = 4
	e := newKeyEnv(t, tenants, services, limit)
	var wg sync.WaitGroup
	errs := make(chan string, tenants*services*perKey*4)
	for s := 0; s < services; s++ {
		for n := 1; n <= tenants; n++ {
			wg.Add(1)
			go func(s, n int) {
				defer wg.Done()
				k := e.keys[[2]int{s, n}]
				other := n%tenants + 1
				for i := 0; i < perKey; i++ {
					key := fmt.Sprintf("A-S%d-%d", s, i)
					if code, body := e.deliver(s, n, key); code != 201 && code != 200 {
						errs <- fmt.Sprintf("key %d/%d delivers %s: %d %.160s", s, n, key, code, body)
					}
					// attempts to reach another tenant: never its data
					for _, try := range []struct {
						path string
						prep func(*http.Request)
					}{
						{fmt.Sprintf("/api/v1/elements?tenant=%d", other), nil},
						{"/api/v1/elements", func(r *http.Request) { r.Header.Set("X-Tenant", fmt.Sprint(other)) }},
						{"/api/v1/elements", nil},
					} {
						code, body := e.v1(k, "GET", try.path, "", try.prep)
						if code != 200 {
							errs <- fmt.Sprintf("key %d/%d reads %s: %d %.160s", s, n, try.path, code, body)
						}
						for _, m := range tenantMark.FindAllStringSubmatch(body, -1) {
							if m[1] != fmt.Sprintf("%03d", n) {
								errs <- fmt.Sprintf("key of tenant %d reads mark %s", n, m[0])
								break
							}
						}
					}
					code, body := e.v1(k, "PUT", "/api/v1/elements/X-"+key+fmt.Sprintf("?tenant=%d", other),
						fmt.Sprintf(`{"type":"application","tenant":%d,"attrs":{"name":"T%03d-S%d-X"}}`, other, n, s),
						func(r *http.Request) { r.Header.Set("X-Tenant", fmt.Sprint(other)) })
					if code != 201 && code != 200 && code != 400 {
						errs <- fmt.Sprintf("key %d/%d writes naming tenant %d: %d %.160s", s, n, other, code, body)
					}
					if code, _ := e.v1(k, "GET", "/api/v1/elements", "", func(r *http.Request) { r.Header.Set(TenantHeader, fmt.Sprint(other)) }); code != 409 {
						errs <- fmt.Sprintf("key %d/%d with the check value of tenant %d: %d, want 409", s, n, other, code)
					}
				}
			}(s, n)
		}
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
	for n := 1; n <= tenants; n++ {
		names := e.names(t, n)
		own := 0
		for key, name := range names {
			m := tenantMark.FindStringSubmatch(name)
			if m == nil || m[1] != fmt.Sprintf("%03d", n) {
				t.Errorf("tenant %d holds %s %q", n, key, name)
				continue
			}
			if strings.HasPrefix(key, "A-") {
				own++
			}
		}
		if own != services*perKey {
			t.Errorf("tenant %d: %d delivered elements, want %d", n, own, services*perKey)
		}
	}
	if c := e.pool.OpenCount(); c > limit {
		t.Errorf("%d files open, limit %d", c, limit)
	}
}

// TestDeliveryKeyRevokeAndExpiry: revoking a key and its expiry take effect
// with the next request, in its tenant only; the other keys of the same
// service account go on.
func TestDeliveryKeyRevokeAndExpiry(t *testing.T) {
	e := newKeyEnv(t, 4, 1, 2)
	for n := 1; n <= 4; n++ {
		if code, body := e.deliver(0, n, "A-1"); code != 201 {
			t.Fatalf("tenant %d: %d %s", n, code, body)
		}
	}
	if rec := call(e.chef, "POST", "/api/tokens/update", `{"id":"`+e.keys[[2]int{0, 1}].id+`","revoke":true}`, nil); rec.Code != 200 {
		t.Fatalf("revoke: %d %s", rec.Code, rec.Body.String())
	}
	testkit.Update(t, e.central, func(tx store.Tx) error {
		k, err := tx.Token(e.keys[[2]int{0, 2}].id)
		if err != nil {
			return err
		}
		k.ExpiresAt = time.Now().Add(-time.Second)
		return tx.PutToken(k)
	})
	for n, want := range map[int]string{1: "token_revoked", 2: "token_expired"} {
		code, body := e.deliver(0, n, "A-2")
		if code != 401 || !strings.Contains(body, want) {
			t.Errorf("tenant %d after the change: %d %.160s, want 401 %s", n, code, body, want)
		}
		if code, _ := e.v1(e.keys[[2]int{0, n}], "GET", "/api/v1/elements", "", nil); code != 401 {
			t.Errorf("tenant %d reads: %d, want 401", n, code)
		}
		if _, ok := e.names(t, n)["A-2"]; ok {
			t.Errorf("tenant %d holds A-2", n)
		}
	}
	for n := 3; n <= 4; n++ {
		if code, body := e.deliver(0, n, "A-2"); code != 201 {
			t.Errorf("other key of the same account in tenant %d: %d %.160s", n, code, body)
		}
	}
}

// TestServiceAccountEmergencyStop: locking a service account ends all its keys
// in all tenants at once, also for writes running at that moment: a delivery
// that had passed the check of its key when the account was locked is not
// saved (401). Keys of other service accounts go on.
func TestServiceAccountEmergencyStop(t *testing.T) {
	const tenants = 6
	e := newKeyEnv(t, tenants, 2, 3)
	// one running delivery per tenant, held between its work and saving
	held := map[string]bool{}
	for n := 1; n <= tenants; n++ {
		held[e.keys[[2]int{0, n}].id] = true
	}
	arrived := make(chan struct{}, tenants)
	release := make(chan struct{})
	beforeKeyCheck = func(id string) {
		if held[id] {
			arrived <- struct{}{}
			<-release
		}
	}
	defer func() { beforeKeyCheck = nil }()
	results := make(chan string, tenants)
	for n := 1; n <= tenants; n++ {
		go func(n int) {
			code, body := e.deliver(0, n, "A-RUNNING")
			results <- fmt.Sprintf("%d %d %s", n, code, body)
		}(n)
	}
	for i := 0; i < tenants; i++ {
		select {
		case <-arrived:
		case <-time.After(10 * time.Second):
			t.Fatal("deliveries did not reach the point before saving")
		}
	}
	// the stop: the answer waits for the mirrors of the open files, which
	// wait for the held deliveries, so it runs in the background
	stopped := make(chan int, 1)
	go func() {
		rec := call(e.chef, "POST", "/api/service-accounts/update", `{"id":"`+e.services[0]+`","active":false}`, nil)
		stopped <- rec.Code
	}()
	if !waitUntil(func() bool {
		locked := false
		testkit.View(t, e.central, func(tx store.Tx) error {
			u, err := tx.User(e.services[0])
			locked = u != nil && !u.Active
			return err
		})
		return locked
	}) {
		t.Fatal("service account not locked")
	}
	close(release)
	for i := 0; i < tenants; i++ {
		var n, code int
		res := <-results
		fmt.Sscanf(res, "%d %d", &n, &code)
		if code != 401 || !strings.Contains(res, "token_revoked") {
			t.Errorf("running delivery in tenant %d: %.160s, want 401 token_revoked", n, res)
		}
	}
	if code := <-stopped; code != 200 {
		t.Errorf("lock: %d", code)
	}
	beforeKeyCheck = nil
	for n := 1; n <= tenants; n++ {
		if _, ok := e.names(t, n)["A-RUNNING"]; ok {
			t.Errorf("tenant %d holds the delivery that ran during the stop", n)
		}
		if code, body := e.deliver(0, n, "A-AFTER"); code != 401 || !strings.Contains(body, "token_revoked") {
			t.Errorf("tenant %d after the stop: %d %.120s", n, code, body)
		}
		if code, body := e.deliver(1, n, "A-OTHER"); code != 201 {
			t.Errorf("other service account in tenant %d: %d %.120s", n, code, body)
		}
	}
}

// waitUntil polls cond for up to five seconds.
func waitUntil(cond func() bool) bool {
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if cond() {
			return true
		}
	}
	return cond()
}
