// Package oplog writes the operations log of the running program: one line per
// event on stderr, with log/slog, as text or JSON (-log-format). Every line
// carries a fixed English event name (event=backup_done) and the text from the
// language file in the language of the program. The audit log in the database
// (who did what) is something else.
//
// Never pass passwords, access keys, session values or hashes as values;
// the setup code is the one exception (event setup_code), as before.
package oplog

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"

	"github.com/sandbox-works/openeam/lang"
)

// Event is one kind of line in the operations log: fixed name, level and
// text key. The list is closed: only this package defines events.
type Event struct {
	name, key string
	level     slog.Level
}

// Name returns the fixed English event name.
func (e Event) Name() string { return e.name }

// Key returns the key of the text in the language file.
func (e Event) Key() string { return e.key }

// Level returns the level of the event.
func (e Event) Level() slog.Level { return e.level }

func ev(name, key string, level slog.Level) Event { return Event{name, key, level} }

// Events of the program. Start and end of the program, settings and notes
// at the start.
var (
	Start        = ev("start", "cli.running", slog.LevelInfo)
	Settings     = ev("settings", "cli.settings", slog.LevelInfo)
	BehindProxy  = ev("behind_proxy", "cli.behind_proxy", slog.LevelInfo)
	MultiTenant  = ev("multi_tenant", "cli.multi_tenant", slog.LevelInfo)
	LanguageFile = ev("language_file", "log.note", slog.LevelInfo)
	SetupCode    = ev("setup_code", "cli.setup_code", slog.LevelInfo)
	StartFailed  = ev("start_failed", "cli.start_aborted", slog.LevelError)
	Failed       = ev("failed", "cli.error", slog.LevelError)
	Stopping     = ev("stopping", "cli.stopping", slog.LevelInfo)
	StopForced   = ev("stop_forced", "cli.stop_forced", slog.LevelWarn)
	Stopped      = ev("stopped", "cli.stopped", slog.LevelInfo)
	Migration    = ev("migration", "cli.migration_backup", slog.LevelInfo)
	BackupDone   = ev("backup_done", "log.backup_auto", slog.LevelInfo)
	BackupPruned = ev("backup_pruned", "log.backup_pruned", slog.LevelInfo)
	BackupFailed = ev("backup_failed", "log.backup_auto_failed", slog.LevelError)
	// TenantBackups: the daily backup of the tenants (multi-tenant mode)
	TenantBackups = ev("tenant_backups", "log.tenant_backups", slog.LevelInfo)
	// ExportSkipped: a tenant left out of a bulk export because of an error
	ExportSkipped = ev("export_skipped", "log.export_skipped", slog.LevelWarn)
	TokensExpire  = ev("tokens_expiring", "log.tokens_expiring", slog.LevelWarn)
	TokenCheck    = ev("token_check_failed", "log.token_check_failed", slog.LevelError)
	HealthFailed  = ev("health_failed", "log.health_failed", slog.LevelError)
	APIError      = ev("api_error", "log.api_error", slog.LevelError)
	UIError       = ev("ui_error", "log.ui_error", slog.LevelError)
	HTTPServer    = ev("http_server", "log.http_server", slog.LevelWarn)
	LoginLocked   = ev("login_locked", "log.login_locked", slog.LevelWarn)
	AddressLocked = ev("address_locked", "log.address_locked", slog.LevelWarn)
	// TenantAuditFailed: an entry for the audit log of a tenant could not be
	// written (multi-tenant mode)
	TenantAuditFailed = ev("tenant_audit_failed", "log.tenant_audit_failed", slog.LevelError)
	// TenantFileFailed: the data file of a tenant failed after the central
	// file had stored a new key (multi-tenant mode)
	TenantFileFailed = ev("tenant_file_failed", "log.tenant_file_failed", slog.LevelError)
	// MirrorFailed: the mirror of accounts in the data file of a tenant
	// could not be written; caught up at the next use of the file
	MirrorFailed = ev("mirror_failed", "log.mirror_failed", slog.LevelError)
	// TenantUnavailable: the data file of a tenant cannot be opened; the
	// tenant is locked until the next start
	TenantUnavailable = ev("tenant_unavailable", "log.tenant_unavailable", slog.LevelError)
	// GenerationFailed: the data file of a tenant was replaced (restore,
	// reset), but its generation could not be counted up; open windows of the
	// tenant get no notice to reload
	GenerationFailed = ev("generation_failed", "log.generation_failed", slog.LevelError)
	// TenantRemoveFailed: the data file of a deleted tenant could not be
	// removed; the next start tries again
	TenantRemoveFailed = ev("tenant_remove_failed", "log.tenant_remove_failed", slog.LevelError)
)

// Events of the certificate.
var (
	CertReloaded     = ev("cert_reloaded", "log.cert_reloaded", slog.LevelInfo)
	CertReloadFailed = ev("cert_reload_failed", "log.cert_reload_failed", slog.LevelError)
	CertExpiring     = ev("cert_expiring", "log.cert_expiring", slog.LevelWarn)
	CertExpired      = ev("cert_expired", "log.cert_expired", slog.LevelError)
)

// All returns every event, for the tests.
func All() []Event {
	return []Event{Start, Settings, BehindProxy, MultiTenant, LanguageFile, SetupCode, StartFailed, Failed,
		Stopping, StopForced, Stopped, Migration, BackupDone, BackupPruned, BackupFailed, TenantBackups, ExportSkipped, TokensExpire, TokenCheck,
		HealthFailed, APIError, UIError, HTTPServer, LoginLocked, AddressLocked, TenantAuditFailed, TenantFileFailed, MirrorFailed, TenantUnavailable, GenerationFailed, TenantRemoveFailed,
		CertReloaded, CertReloadFailed, CertExpiring, CertExpired}
}

// Formats lists the allowed values of -log-format.
var Formats = []string{"text", "json"}

var (
	mu     sync.RWMutex
	logger = newLogger(os.Stderr, "text")
)

func newLogger(w io.Writer, format string) *slog.Logger {
	if format == "json" {
		return slog.New(slog.NewJSONHandler(w, nil))
	}
	return slog.New(slog.NewTextHandler(plainPaths{w}, nil))
}

// plainPaths writes the lines of the text format with single backslashes, so
// that people can read and copy Windows paths. Only a doubled backslash
// inside quotes changes; quotes and line breaks stay escaped, so an event
// stays one line. Tools read the JSON format.
type plainPaths struct{ w io.Writer }

func (p plainPaths) Write(line []byte) (int, error) {
	out := make([]byte, 0, len(line))
	quoted := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if quoted && c == '\\' && i+1 < len(line) { // an escape: always two characters
			i++
			if line[i] != '\\' {
				out = append(out, c)
			}
			out = append(out, line[i])
			continue
		}
		if c == '"' {
			quoted = !quoted
		}
		out = append(out, c)
	}
	if _, err := p.w.Write(out); err != nil {
		return 0, err
	}
	return len(line), nil
}

// Setup sets where the operations log goes and in which format ("text" or
// "json"); the program calls it once at the start, tests to capture it.
// The standard log package writes there as well.
func Setup(w io.Writer, format string) {
	l := newLogger(w, format)
	mu.Lock()
	logger = l
	mu.Unlock()
	slog.SetDefault(l)
}

// Log writes the event with the values kv (name, value, …): the text from
// the language file with these values, and the values as fields.
func (e Event) Log(kv ...any) {
	attrs := []any{slog.String("event", e.name)}
	for i := 0; i+1 < len(kv); i += 2 {
		name, _ := kv[i].(string)
		attrs = append(attrs, slog.String(name, value(kv[i+1])))
	}
	mu.RLock()
	l := logger
	mu.RUnlock()
	l.Log(context.Background(), e.level, lang.Tr(lang.Default, e.key, kv...), attrs...)
}

// value turns a field value into text (errors with their German text, as
// in the terminal).
func value(v any) string {
	switch x := v.(type) {
	case error:
		return x.Error()
	case string:
		return x
	case lang.Arg: // a date or quoted value: as in the text
		return x.In(lang.Default)
	default:
		return fmt.Sprint(x)
	}
}

// Writer returns a writer that logs every line as event e with the field
// "error"; for the error output of the HTTP server (TLS handshakes and so
// on), whose texts come from Go itself.
func (e Event) Writer() io.Writer { return lineWriter{e} }

type lineWriter struct{ e Event }

func (w lineWriter) Write(p []byte) (int, error) {
	for _, line := range bytes.Split(bytes.TrimRight(p, "\n"), []byte("\n")) {
		if s := strings.TrimSpace(string(line)); s != "" {
			w.e.Log("error", s)
		}
	}
	return len(p), nil
}
