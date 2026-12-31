package server

// Uploads of the import wizard and file imports over /api/v1 in memory. The
// memory belongs to all tenants together, so it has limits: uploads per
// account, an estimate of the memory of all kept uploads and running imports
// together, a lifetime, and a cleanup on a timer.

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/lang"
)

// uploadLimits are the limits of the uploads; tests lower them.
type uploadLimits struct {
	perAccount int           // uploads kept per account; a new one replaces the oldest
	running    int           // file imports over /api/v1 at the same time per account
	total      int64         // estimated memory of all kept uploads and running imports
	ttl        time.Duration // lifetime of an upload
	sweep      time.Duration // interval of the cleanup
	file       int64         // size of one uploaded file (request body of the wizard)
}

// defaultUploadLimits are the limits of the program.
var defaultUploadLimits = uploadLimits{perAccount: 2, running: 2, total: 256 << 20, ttl: 30 * time.Minute,
	sweep: time.Minute, file: 32 << 20}

// uploadStore holds the uploads and the memory of running imports.
type uploadStore struct {
	mu      sync.Mutex
	lim     uploadLimits
	items   map[string]*Upload
	running map[string]int // account -> running imports over /api/v1
	busy    int64          // memory reserved by running imports
	now     func() time.Time
}

func newUploadStore(lim uploadLimits) *uploadStore {
	return &uploadStore{lim: lim, items: map[string]*Upload{}, running: map[string]int{}, now: time.Now}
}

// uploadStore returns the uploads of the server, created at first use.
func (sv *Server) uploadStore() *uploadStore {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	if sv.uploads == nil {
		sv.uploads = newUploadStore(defaultUploadLimits)
	}
	return sv.uploads
}

// uploadError is a refused upload with its status (413 or 429).
type uploadError struct {
	status int
	msg    lang.Msg
}

func (e *uploadError) Error() string { return e.msg.In(lang.Default) }

// Message returns the text of the error (lang.MsgError).
func (e *uploadError) Message() lang.Msg { return e.msg }

func (s *uploadStore) busyError() *uploadError {
	return &uploadError{status: 429, msg: lang.NewMsg("err.upload.busy", "mb", s.lim.total>>20)}
}

// usedLocked is the memory of the kept uploads and the running imports.
func (s *uploadStore) usedLocked() int64 {
	n := s.busy
	for _, u := range s.items {
		n += u.Size
	}
	return n
}

// put keeps an upload under id. The oldest uploads of the same account make
// room; refused (413) if the file alone needs more than all uploads may,
// or (429) if all uploads together would need more.
func (s *uploadStore) put(id string, u *Upload) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweepLocked()
	if u.Size > s.lim.total {
		return &uploadError{status: 413, msg: lang.NewMsg("err.upload.memory_too_large", "mb", s.lim.total>>20)}
	}
	var own []string
	for k, x := range s.items {
		if x.UserID == u.UserID {
			own = append(own, k)
		}
	}
	slices.SortFunc(own, func(a, b string) int { return s.items[a].Created.Compare(s.items[b].Created) })
	for len(own) >= s.lim.perAccount && len(own) > 0 {
		delete(s.items, own[0])
		own = own[1:]
	}
	if s.usedLocked()+u.Size > s.lim.total {
		return s.busyError()
	}
	if u.Created.IsZero() {
		u.Created = s.now()
	}
	s.items[id] = u
	return nil
}

// set keeps an upload without any check (tests).
func (s *uploadStore) set(id string, u *Upload) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items[id] = u
}

// get returns upload id if it belongs to the account and the tenant and has
// not expired.
func (s *uploadStore) get(id, userID string, tenant int64) *Upload {
	s.mu.Lock()
	defer s.mu.Unlock()
	up := s.items[id]
	if up == nil || up.UserID != userID || up.Tenant != tenant || s.expired(up) {
		return nil
	}
	return up
}

// dropTenant removes every upload of tenant n (after a restore: a preview
// of the data before must not be applied to the restored ones).
func (s *uploadStore) dropTenant(n int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, u := range s.items {
		if u.Tenant == n {
			delete(s.items, k)
		}
	}
}

func (s *uploadStore) expired(u *Upload) bool { return s.now().Sub(u.Created) >= s.lim.ttl }

// sweepLocked removes the expired uploads.
func (s *uploadStore) sweepLocked() {
	for k, u := range s.items {
		if s.expired(u) {
			delete(s.items, k)
		}
	}
}

// count returns the number of kept uploads (tests).
func (s *uploadStore) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.items)
}

// importSlot is a running file import over /api/v1: it holds a place of
// its account and, once the file is read, its memory.
type importSlot struct {
	s       *uploadStore
	account string
	size    int64
	once    sync.Once
}

// begin takes a place for a file import of the account (429 if it already
// runs as many as allowed).
func (s *uploadStore) begin(account string) (*importSlot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running[account] >= s.lim.running {
		return nil, &uploadError{status: 429, msg: lang.NewMsg("err.upload.running", "n", s.lim.running)}
	}
	s.running[account]++
	return &importSlot{s: s, account: account}, nil
}

// hold reserves the memory of the read file (429 if all uploads and
// imports together would need more than allowed, 413 if it alone does).
func (sl *importSlot) hold(size int64) error {
	s := sl.s
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweepLocked()
	if size > s.lim.total {
		return &uploadError{status: 413, msg: lang.NewMsg("err.upload.memory_too_large", "mb", s.lim.total>>20)}
	}
	if s.usedLocked()+size > s.lim.total {
		return s.busyError()
	}
	s.busy += size
	sl.size += size
	return nil
}

// done gives place and memory back.
func (sl *importSlot) done() {
	sl.once.Do(func() {
		s := sl.s
		s.mu.Lock()
		defer s.mu.Unlock()
		s.busy -= sl.size
		if s.running[sl.account]--; s.running[sl.account] <= 0 {
			delete(s.running, sl.account)
		}
	})
}

// WatchUploads removes expired uploads on a timer until ctx ends (end of
// the program); started by main.
func (sv *Server) WatchUploads(ctx context.Context) {
	s := sv.uploadStore()
	t := time.NewTicker(s.lim.sweep)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.mu.Lock()
			s.sweepLocked()
			s.mu.Unlock()
		}
	}
}

// writeUploadError answers a refused upload of the wizard: 413 or 429
// (with Retry-After) and the text; false if err is no such refusal.
func writeUploadError(w http.ResponseWriter, r *http.Request, err error) bool {
	ue, ok := err.(*uploadError)
	if !ok {
		return false
	}
	if ue.status == 429 {
		w.Header().Set("Retry-After", strconv.Itoa(60))
	}
	fail(w, ue.status, ue.msg.In(requestLang(r)))
	return true
}

// uploadSize is the estimated memory of read sheets.
func uploadSize(sheets []importer.Sheet) int64 { return importer.SheetsSize(sheets) }

// apiUploadFail answers a refused file import over /api/v1 as problem:
// 413 payload_too_large or 429 rate_limited with Retry-After.
func apiUploadFail(w http.ResponseWriter, r *http.Request, err error) {
	ue, ok := err.(*uploadError)
	if !ok {
		apiWriteFail(w, r, err)
		return
	}
	code := "payload_too_large"
	if ue.status == 429 {
		code = "rate_limited"
		w.Header().Set("Retry-After", strconv.Itoa(60))
	}
	writeProblem(w, r, Problem{Status: ue.status, Code: code, Detail: ue.msg.In(apiLang(r))})
}
