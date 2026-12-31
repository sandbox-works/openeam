package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"slices"
	"strings"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/server"
	"github.com/sandbox-works/openeam/internal/store"
)

// result is one measurement; the JSON lines go into the write-up.
type result struct {
	Step    string  `json:"step"`
	Status  int     `json:"status,omitempty"`
	FirstMS float64 `json:"first_ms"`
	MedMS   float64 `json:"median_ms,omitempty"`
	Bytes   int64   `json:"bytes,omitempty"`
	RSSMB   float64 `json:"rss_peak_mb"`
	Note    string  `json:"note,omitempty"`
}

// bench is a running program (in this process, with the HTTP server of the
// program on a free port) and a logged-in client.
type bench struct {
	repo    *store.SQLiteRepo
	base    string
	web     *http.Client // session of the admin (cookie)
	read    string       // read key
	deliver string       // delivery key, source "loadtest-import"
	srv     *http.Server
	keys    []string // all element keys, sorted
	apps    []string // application keys
	results []result
	profile string // folder for CPU profiles, empty = none
	out     io.Writer
}

func runMeasure(args []string) error {
	fs := flag.NewFlagSet("measure", flag.ExitOnError)
	db := fs.String("db", "", "generated database (changed by the measurement: import, one manual change, backup)")
	reps := fs.Int("reps", 3, "repetitions per read endpoint")
	profile := fs.String("profile", "", "folder for CPU profiles per step (empty = none)")
	jsonOut := fs.String("json", "", "file for the results as JSON lines")
	fs.Parse(args)
	if *db == "" {
		return fmt.Errorf("-db is missing")
	}
	if err := guardPath(*db); err != nil {
		return err
	}
	b, err := start(*db)
	if err != nil {
		return err
	}
	defer b.stop()
	b.profile = *profile
	b.out = os.Stdout
	if err := b.setup(); err != nil {
		return err
	}
	date := "2028-06-30"
	last := ""
	if len(b.keys) > 1 {
		last = "&after=c1." + base64.RawURLEncoding.EncodeToString([]byte(b.keys[len(b.keys)-2]))
	}
	app := b.apps[len(b.apps)/2]
	steps := []struct{ name, path string }{
		{"state", "/api/state"},
		{"picture current", "/api/picture?mode=" + model.ModeCurrent},
		{"picture target", "/api/picture?mode=" + model.ModeTarget + "&date=" + date},
		{"gaps", "/api/gaps"},
		{"portfolio", "/api/portfolio"},
		{"graph", "/api/graph?key=" + app},
		{"audit first page", "/api/audit"},
		{"audit filtered (kind and dates)", "/api/audit?action=" + accounts.AuditActions[3] + "&from=2026-01-01&to=2026-06-30"},
		{"audit page 1000", "/api/audit?page=1000"},
		{"v1 elements first page", "/api/v1/elements"},
		{"v1 elements last page", "/api/v1/elements?limit=100" + last},
		{"v1 gaps", "/api/v1/gaps"},
	}
	for _, s := range steps {
		b.get(s.name, s.path, *reps)
	}
	b.loadOnly(*reps)
	b.importRows(1000)
	b.manualChange(app)
	b.backup()
	b.fileSize(*db)
	fmt.Fprintf(b.out, "Go heap in use now: %.0f MB\n", heapMB())
	if *jsonOut != "" {
		f, err := os.Create(*jsonOut)
		if err != nil {
			return err
		}
		defer f.Close()
		for _, r := range b.results {
			json.NewEncoder(f).Encode(r)
		}
	}
	return nil
}

// start opens the database like the program (store.Open with migrations),
// builds the server and waits for the status check.
func start(db string) (*bench, error) {
	t0 := time.Now()
	repo, err := store.OpenSQLite(db)
	if err != nil {
		return nil, err
	}
	tOpen := time.Since(t0)
	sv := server.NewServer(repo, nil)
	sv.Version = "loadtest"
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	srv := server.NewHTTPServer(server.NetConfig{Addr: ln.Addr().String()}, sv.Routes())
	go srv.Serve(ln)
	jar, _ := cookiejar.New(nil)
	b := &bench{repo: repo, base: "http://" + ln.Addr().String(), web: &http.Client{Jar: jar}, srv: srv, out: os.Stdout}
	resp, err := http.Get(b.base + "/api/v1/health")
	if err != nil {
		return nil, err
	}
	resp.Body.Close()
	b.add(result{Step: "start (open with migration check, server, status check)", Status: resp.StatusCode, FirstMS: ms(time.Since(t0)), Note: fmt.Sprintf("open %s", round(tOpen))})
	return b, nil
}

func (b *bench) stop() {
	b.srv.Close()
	b.repo.Close()
}

// setup logs in the admin and creates a service account with a read and a
// delivery key (not measured).
func (b *bench) setup() error {
	body := fmt.Sprintf(`{"username":%q,"password":%q}`, adminName, adminPassword)
	resp, err := b.web.Post(b.base+"/api/auth/login", "application/json", strings.NewReader(body))
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("login: %d", resp.StatusCode)
	}
	now := time.Now()
	exp := now.AddDate(0, 6, 0).Format(time.DateOnly)
	return b.repo.Update(func(tx store.Tx) error {
		admin, err := tx.UserByName(adminName)
		if err != nil {
			return err
		}
		acc, err := tx.UserByName("loadtest-api")
		if err != nil {
			return err
		}
		if acc == nil {
			if acc, err = accounts.CreateServiceAccount(tx, admin, accounts.NewServiceAccount{Username: "loadtest-api", DisplayName: "loadtest-api"}, "127.0.0.1", now); err != nil {
				return err
			}
		}
		if _, b.read, err = accounts.CreateAPIToken(tx, admin, accounts.NewTokenRequest{UserID: acc.ID, Label: "read", Role: model.TokenRead, Expires: exp}, "127.0.0.1", now); err != nil {
			return err
		}
		if _, b.deliver, err = accounts.CreateAPIToken(tx, admin, accounts.NewTokenRequest{UserID: acc.ID, Label: "deliver", Role: model.TokenDeliver, Source: "loadtest-import", Priority: 40, Expires: exp}, "127.0.0.1", now); err != nil {
			return err
		}
		es, err := tx.Elements()
		if err != nil {
			return err
		}
		for _, e := range es {
			b.keys = append(b.keys, e.Key)
			if e.Type == model.TypeApplication {
				b.apps = append(b.apps, e.Key)
			}
		}
		slices.Sort(b.keys)
		return nil
	})
}

// do sends one request and reads the whole answer; it returns status and size.
func (b *bench) do(req *http.Request) (int, int64, error) {
	st, n, _, err := b.send(req, false)
	return st, n, err
}

// send sends one request; with keep it also returns the answer.
func (b *bench) send(req *http.Request, keep bool) (int, int64, []byte, error) {
	cl := b.web
	if strings.HasPrefix(req.URL.Path, "/api/v1/") {
		cl = http.DefaultClient
		if req.Header.Get("Authorization") == "" {
			req.Header.Set("Authorization", "Bearer "+b.read)
		}
	}
	resp, err := cl.Do(req)
	if err != nil {
		return 0, 0, nil, err
	}
	defer resp.Body.Close()
	if keep {
		body, err := io.ReadAll(resp.Body)
		return resp.StatusCode, int64(len(body)), body, err
	}
	n, err := io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, n, nil, err
}

// get measures a read endpoint: first call and median of reps calls.
func (b *bench) get(name, path string, reps int) {
	stopProf := b.startProfile(name)
	var times []time.Duration
	var status int
	var size int64
	var note string
	for range max(reps, 1) {
		req, _ := http.NewRequest("GET", b.base+path, nil)
		t0 := time.Now()
		st, n, err := b.do(req)
		times = append(times, time.Since(t0))
		status, size = st, n
		if err != nil {
			note = err.Error()
			break
		}
	}
	stopProf()
	first := times[0]
	slices.Sort(times)
	b.add(result{Step: name, Status: status, FirstMS: ms(first), MedMS: ms(times[len(times)/2]), Bytes: size, Note: note})
}

// loadOnly measures only reading all elements and relations from the
// database (the part of SQLite and the store in /api/state and the others).
func (b *bench) loadOnly(reps int) {
	stopProf := b.startProfile("store load")
	var times []time.Duration
	var ne, nr int
	for range max(reps, 1) {
		t0 := time.Now()
		b.repo.View(func(tx store.Tx) error {
			es, err := tx.Elements()
			if err != nil {
				return err
			}
			rs, err := tx.Relations()
			ne, nr = len(es), len(rs)
			return err
		})
		times = append(times, time.Since(t0))
	}
	stopProf()
	first := times[0]
	slices.Sort(times)
	b.add(result{Step: "store load (all elements and relations)", FirstMS: ms(first), MedMS: ms(times[len(times)/2]), Note: fmt.Sprintf("%d elements, %d relations", ne, nr)})
}

// importRows imports n application rows via POST /api/v1/imports: half of
// them change existing applications, half are new.
func (b *bench) importRows(n int) {
	data, err := importFile(b.apps, n)
	if err != nil {
		b.add(result{Step: "import", Note: err.Error()})
		return
	}
	stopProf := b.startProfile("import")
	t0 := time.Now()
	st, size, body, err := b.postImport(data, b.deliver)
	d := time.Since(t0)
	stopProf()
	note := importNote(body)
	if err != nil {
		note = err.Error()
	}
	b.add(result{Step: fmt.Sprintf("import %d rows (v1, xlsx)", n), Status: st, FirstMS: ms(d), Bytes: size, Note: note})
}

// importNote summarises the answer of /api/v1/imports (new, changed, errors).
func importNote(body []byte) string {
	var out struct {
		Sheets []struct {
			Result struct {
				New, Changed, Unchanged, Errors int
			}
		}
	}
	if json.Unmarshal(body, &out) != nil || len(out.Sheets) == 0 {
		return strings.TrimSpace(string(body[:min(len(body), 200)]))
	}
	r := out.Sheets[0].Result
	return fmt.Sprintf("new %d, changed %d, unchanged %d, errors %d", r.New, r.Changed, r.Unchanged, r.Errors)
}

func (b *bench) postImport(data []byte, key string) (int, int64, []byte, error) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "loadtest.xlsx")
	fw.Write(data)
	mw.WriteField("target", model.TypeApplication)
	m, _ := json.Marshal(map[string]any{"keyColumn": "key", "columns": map[string]string{"name": model.AttrName, "version": model.AttrVersion, "vendor": model.AttrVendor}})
	mw.WriteField("mapping", string(m))
	mw.Close()
	req, _ := http.NewRequest("POST", b.base+"/api/v1/imports", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+key)
	return b.send(req, true)
}

// importFile builds an xlsx file with n application rows.
func importFile(apps []string, n int) ([]byte, error) {
	rows := [][]string{{"key", "name", "version", "vendor"}}
	for i := range n {
		key := fmt.Sprintf("LT-%07d", i)
		if i%2 == 0 && i/2 < len(apps) {
			key = apps[(i/2*7919)%len(apps)]
		}
		rows = append(rows, []string{key, "imported " + key, fmt.Sprintf("%d.%d", i%9, i%7), "vendor " + fmt.Sprint(i%40)})
	}
	return importer.WriteXLSX([]importer.XlsxSheet{{Name: "apps", Rows: rows, Header: true}})
}

// manualChange measures one manual change in the UI (POST /api/manual/attr).
func (b *bench) manualChange(key string) {
	body := fmt.Sprintf(`{"key":%q,"attr":%q,"value":"changed by hand"}`, key, model.AttrVersion)
	req, _ := http.NewRequest("POST", b.base+"/api/manual/attr", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	t0 := time.Now()
	st, _, err := b.do(req)
	note := ""
	if err != nil {
		note = err.Error()
	}
	b.add(result{Step: "manual change (one field)", Status: st, FirstMS: ms(time.Since(t0)), Note: note})
}

// backup measures POST /api/backup (VACUUM INTO next to the database).
func (b *bench) backup() {
	req, _ := http.NewRequest("POST", b.base+"/api/backup", nil)
	t0 := time.Now()
	st, _, body, err := b.send(req, true)
	d := time.Since(t0)
	var out struct{ Size int64 }
	json.Unmarshal(body, &out)
	note := ""
	if err != nil {
		note = err.Error()
	}
	b.add(result{Step: "backup (VACUUM INTO)", Status: st, FirstMS: ms(d), Bytes: out.Size, Note: note})
}

func (b *bench) fileSize(db string) {
	var size int64
	for _, p := range []string{db, db + "-wal", db + "-journal"} {
		if fi, err := os.Stat(p); err == nil {
			size += fi.Size()
		}
	}
	b.add(result{Step: "database file", Bytes: size})
}

func (b *bench) add(r result) {
	r.RSSMB = rssPeakMB()
	b.results = append(b.results, r)
	med := ""
	if r.MedMS > 0 {
		med = fmt.Sprintf(" median %9.1f ms", r.MedMS)
	}
	size := ""
	if r.Bytes > 0 {
		size = fmt.Sprintf(" %9.1f MB", mb(r.Bytes))
	}
	fmt.Fprintf(b.out, "%-55s %3d first %9.1f ms%s%s  peak RSS %6.0f MB %s\n", r.Step, r.Status, r.FirstMS, med, size, r.RSSMB, r.Note)
}

// startProfile writes a CPU profile of the step if -profile is set.
func (b *bench) startProfile(name string) func() {
	if b.profile == "" {
		return func() {}
	}
	os.MkdirAll(b.profile, 0o755)
	f, err := os.Create(filepath.Join(b.profile, strings.ReplaceAll(name, " ", "_")+".pprof"))
	if err != nil {
		return func() {}
	}
	pprof.StartCPUProfile(f)
	return func() { pprof.StopCPUProfile(); f.Close() }
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

// rssPeakMB reads the peak resident memory of this process (Linux only).
func rssPeakMB() float64 {
	b, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0
	}
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "VmHWM:") {
			var kb float64
			fmt.Sscan(strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(l, "VmHWM:"), "kB")), &kb)
			return kb / 1024
		}
	}
	return 0
}

func heapMB() float64 {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return float64(m.HeapInuse) / (1 << 20)
}
