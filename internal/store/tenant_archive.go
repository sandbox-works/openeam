package store

// Archive, reactivate and delete one tenant while the program runs: the files
// of these steps. Every step runs while the tenant is closed (replaceFile),
// takes the change of the central file as a function (commit) and changes
// nothing if its backup or commit fails. Also here: the copy of an archived
// file for the bulk export, and the number of bulk exports that are kept.

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sandbox-works/openeam/internal/oplog"
)

// archivePrefix starts the name of the backup made before archiving.
const archivePrefix = "openeam-vor-archivieren-"

// DeletedDirName is the folder of the last backups of deleted tenants below
// the backup folder of the installation; the program never deletes there.
const DeletedDirName = "deleted"

// ErrStepBackup: the backup before archiving or deleting failed; nothing
// was changed.
var ErrStepBackup = errors.New("store: backup before the step failed")

// Retired says whether the pool opens no file for tenant n because it is
// archived or deleted.
func (p *TenantFiles) Retired(n int64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.retired[n]
}

// Retire marks tenant n as archived or deleted at the start of the program,
// before the first request (the central file knows the status).
func (p *TenantFiles) Retire(n int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.retired[n] = true
}

func (p *TenantFiles) setRetired(n int64, on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if on {
		p.retired[n] = true
	} else {
		delete(p.retired, n)
	}
}

// backupInfo describes the new backup file at path.
func backupInfo(path string, now time.Time) TenantBackup {
	b := TenantBackup{Name: filepath.Base(path), Kind: backupKind(filepath.Base(path)), At: now}
	if fi, err := os.Stat(path); err == nil {
		b.Size, b.At = fi.Size(), fi.ModTime()
	}
	return b
}

// Archive closes tenant n for every use: running transactions get up to
// wait to end (otherwise ErrTenantBusy), the file is copied into the backup
// folder of n as openeam-vor-archivieren-….db (otherwise ErrStepBackup), then
// commit stores the new status centrally and the pool opens the file no
// more. The file itself stays in its place, byte for byte. If commit fails,
// the copy is removed and the tenant goes on. ErrNoTenantFile without a
// file.
func (p *TenantFiles) Archive(n int64, now time.Time, wait time.Duration, commit func(TenantBackup) error) (TenantBackup, error) {
	path, err := p.tenantFile(n)
	if err != nil {
		return TenantBackup{}, err
	}
	dir, err := TenantBackupDir(p.dir, n)
	if err != nil {
		return TenantBackup{}, err
	}
	var b TenantBackup
	err = p.replaceFile(n, wait, func() error {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("%w: %v", ErrStepBackup, err)
		}
		target := backupName(dir, archivePrefix, now)
		if err := copyFile(path, target); err != nil {
			return fmt.Errorf("%w: %v", ErrStepBackup, err)
		}
		b = backupInfo(target, now)
		if err := commit(b); err != nil {
			os.Remove(target)
			return err
		}
		p.setRetired(n, true)
		return nil
	})
	if err != nil {
		return TenantBackup{}, err
	}
	return b, nil
}

// Reactivate opens the archived tenant n again: commit stores the new
// status centrally, then the pool opens the file with the next request; a
// lock after a failed opening ends too. ErrNoTenantFile without a file (an
// empty one must not take its place).
func (p *TenantFiles) Reactivate(n int64, wait time.Duration, commit func() error) error {
	if _, err := p.tenantFile(n); err != nil {
		return err
	}
	return p.replaceFile(n, wait, func() error {
		if err := commit(); err != nil {
			return err
		}
		p.setRetired(n, false)
		return nil
	})
}

// TenantFileLabel returns the name of a file about tenant n: the number
// with six digits and the name in small letters a–z, digits and '-'
// (umlauts written out), at most 40 characters. Nothing else of the name
// reaches a path.
func TenantFileLabel(n int64, name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		s := ""
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			s = string(r)
		case r == 'ä':
			s = "ae"
		case r == 'ö':
			s = "oe"
		case r == 'ü':
			s = "ue"
		case r == 'ß':
			s = "ss"
		}
		if s == "" {
			dash = b.Len() > 0
			continue
		}
		if dash {
			b.WriteByte('-')
			dash = false
		}
		b.WriteString(s)
	}
	slug := b.String()
	if len(slug) > 40 {
		slug = strings.TrimRight(slug[:40], "-")
	}
	if slug == "" {
		return fmt.Sprintf("%06d", n)
	}
	return fmt.Sprintf("%06d-%s", n, slug)
}

// DeletedBackupDir returns the folder of the last backups of deleted
// tenants: dir/backups/deleted.
func DeletedBackupDir(dir string) string {
	return filepath.Join(dir, BackupDirName, DeletedDirName)
}

// Delete removes the data file of the archived tenant n: first a copy into
// DeletedBackupDir, named after number, name and time and compared with the
// file (otherwise ErrStepBackup, nothing changed), then commit stores the
// status centrally, then the file goes. If commit fails, the copy is
// removed again and everything stays. If only the removal of the file fails,
// the tenant is deleted all the same: the failure goes to the operations
// log and the next start removes the file (FinishDelete). Earlier backups
// of the tenant and bulk exports stay.
func (p *TenantFiles) Delete(n int64, name string, now time.Time, wait time.Duration, commit func(TenantBackup) error) (TenantBackup, error) {
	path, err := p.tenantFile(n)
	if err != nil {
		return TenantBackup{}, err
	}
	dir := DeletedBackupDir(p.dir)
	var b TenantBackup
	err = p.replaceFile(n, wait, func() error {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("%w: %v", ErrStepBackup, err)
		}
		target := backupName(dir, TenantFileLabel(n, name)+"-", now)
		if err := copyFile(path, target); err != nil {
			return fmt.Errorf("%w: %v", ErrStepBackup, err)
		}
		if err := sameFile(path, target); err != nil {
			os.Remove(target)
			return fmt.Errorf("%w: %v", ErrStepBackup, err)
		}
		b = backupInfo(target, now)
		if err := commit(b); err != nil {
			os.Remove(target)
			return err
		}
		p.setRetired(n, true)
		p.FinishDelete(n)
		return nil
	})
	if err != nil {
		return TenantBackup{}, err
	}
	return b, nil
}

// FinishDelete removes the data file of tenant n, which the central file
// knows as deleted, if it is still there (Delete, and the start of the
// program after an interruption). A failure goes to the operations log.
func (p *TenantFiles) FinishDelete(n int64) {
	path, err := p.tenantFile(n)
	if err != nil {
		return // gone already
	}
	if err := removeTenantFile(path); err != nil {
		oplog.TenantRemoveFailed.Log("tenant", n, "error", err)
	}
}

// removeTenantFile removes the data file of a deleted tenant; tests replace
// it to simulate an interruption.
var removeTenantFile = os.Remove

// sameFile returns an error unless both files hold the same bytes.
func sameFile(a, b string) error {
	fa, err := os.Open(a)
	if err != nil {
		return err
	}
	defer fa.Close()
	fb, err := os.Open(b)
	if err != nil {
		return err
	}
	defer fb.Close()
	ba, bb := make([]byte, 1<<16), make([]byte, 1<<16)
	for {
		na, ea := io.ReadFull(fa, ba)
		nb, eb := io.ReadFull(fb, bb)
		if !bytes.Equal(ba[:na], bb[:nb]) {
			return errors.New("store: copy differs from the file")
		}
		if ea != nil || eb != nil {
			end := func(e error) bool { return errors.Is(e, io.EOF) || errors.Is(e, io.ErrUnexpectedEOF) }
			if end(ea) && end(eb) {
				return nil
			}
			return cmpErr(ea, eb)
		}
	}
}

// ReadArchived runs fn with a copy of the data file of the archived tenant
// n, opened and upgraded outside the pool and removed afterwards; the file
// itself is only read and stays byte for byte (bulk export).
func (p *TenantFiles) ReadArchived(n int64, fn func(d DataStore) error) error {
	path, err := p.tenantFile(n)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(p.ExportDir(), 0o700); err != nil {
		return err
	}
	part := filepath.Join(p.ExportDir(), fmt.Sprintf(".archived-%06d.part", n))
	os.Remove(part) // left by an interruption
	if err := copyFile(path, part); err != nil {
		return err
	}
	defer os.Remove(part)
	r, err := p.open(part, n)
	if err != nil {
		return err
	}
	defer closeRepo(r)
	if m, ok := r.(interface {
		MigrationBackup() (string, int, int)
	}); ok {
		if b, _, _ := m.MigrationBackup(); b != "" {
			defer os.Remove(b) // the backup of a copy that goes itself
		}
	}
	return fn(DataOf(r))
}

// exportName matches the bulk exports the program writes: time and the
// number of a further one in the same second.
var exportName = regexp.MustCompile(`^openeam-export-(\d{4}-\d{2}-\d{2}-\d{6})(?:-(\d+))?\.zip$`)

// PruneExports removes the oldest bulk exports beyond keep and returns
// their names, oldest first. newest, the file just written, always stays,
// also with a clock set back. Only files named like a bulk export count;
// anything else in the folder is left alone, as are the backups.
func (p *TenantFiles) PruneExports(keep int, newest string) ([]string, error) {
	all, err := p.exports()
	if err != nil {
		return nil, err
	}
	files := slices.DeleteFunc(all, func(e export) bool { return e.name == newest })
	gone := []string{}
	for len(files) > max(keep-1, 0) {
		if err := os.Remove(filepath.Join(p.ExportDir(), files[0].name)); err != nil {
			return gone, err
		}
		gone = append(gone, files[0].name)
		files = files[1:]
	}
	return gone, nil
}

// export is a bulk export in the folder exports: file name, time from the
// name, number of a further one in the same second.
type export struct {
	name, at string
	n        int
}

// exports returns the bulk exports in the folder exports, oldest first;
// none without the folder. Only files named like a bulk export count.
func (p *TenantFiles) exports() ([]export, error) {
	es, err := os.ReadDir(p.ExportDir())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var files []export
	for _, e := range es {
		m := exportName.FindStringSubmatch(e.Name())
		if m == nil || !e.Type().IsRegular() {
			continue
		}
		n, _ := strconv.Atoi(m[2])
		files = append(files, export{e.Name(), m[1], n})
	}
	slices.SortFunc(files, func(a, b export) int {
		if c := strings.Compare(a.at, b.at); c != 0 {
			return c
		}
		return a.n - b.n
	})
	return files, nil
}

// ExportInfo is the newest bulk export (check before archiving): file
// name, time of the run (from the name, local time) and the names of the
// files in it; Entries is empty when the ZIP file cannot be read.
type ExportInfo struct {
	Name    string
	At      time.Time
	Entries []string
}

// NewestExport returns the newest bulk export in the folder exports; false
// if there is none.
func (p *TenantFiles) NewestExport() (ExportInfo, bool, error) {
	files, err := p.exports()
	if err != nil || len(files) == 0 {
		return ExportInfo{}, false, err
	}
	e := files[len(files)-1]
	at, err := time.ParseInLocation("2006-01-02-150405", e.at, time.Local)
	if err != nil {
		return ExportInfo{}, false, err
	}
	info := ExportInfo{Name: e.name, At: at, Entries: []string{}}
	if z, err := zip.OpenReader(filepath.Join(p.ExportDir(), e.name)); err == nil {
		for _, f := range z.File {
			info.Entries = append(info.Entries, f.Name)
		}
		z.Close()
	}
	return info, true, nil
}

// LastChange returns the time of the newest entry in the audit log of
// tenant n, entries of the kinds ignore left out (like changeMark); zero
// without such an entry. It reads the data file only, without the pool and
// without upgrading it. ErrNoTenantFile if the tenant has no data file.
func (p *TenantFiles) LastChange(n int64, ignore ...string) (time.Time, error) {
	path, err := p.tenantFile(n)
	if err != nil {
		return time.Time{}, err
	}
	db, err := readOnly(path)
	if err != nil {
		return time.Time{}, err
	}
	defer db.Close()
	q := `SELECT COALESCE(MAX(at), 0) FROM audit_log`
	args := []any{}
	if len(ignore) > 0 {
		q += ` WHERE action NOT IN (?` + strings.Repeat(`, ?`, len(ignore)-1) + `)`
		for _, a := range ignore {
			args = append(args, a)
		}
	}
	var ms int64
	if err := db.QueryRow(q, args...).Scan(&ms); err != nil || ms == 0 {
		return time.Time{}, err
	}
	return time.UnixMilli(ms), nil
}
