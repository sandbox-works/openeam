package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/testkit"
)

// The program never connects to anything outside: the user interface loads
// only its own files, there is no telemetry and no search for updates. The
// tests below hold that for the user interface, the texts and the Go code;
// TestContentSecurityPolicy in internal/server holds it for the browser.

var (
	// outsideURLRE: an address with a host, also without a scheme ("//host").
	outsideURLRE = regexp.MustCompile("(?i)(?:\\b(?:https?|wss?|ftp):)?//[a-z0-9\\[][^\\s\"'`<>)]*")
	// outsideLoadRE: ways of a page to load or send something.
	outsideLoadRE = regexp.MustCompile(`@import|@font-face|\burl\(|\bWebSocket\b|\bEventSource\b|\bsendBeacon\b|\bimportScripts\b|\bimport\(|\bXMLHttpRequest\b|\bserviceWorker\b|\bRTCPeerConnection\b|\bfetch\(`)
	// outsideRefRE: the attributes of the HTML page that load something.
	outsideRefRE = regexp.MustCompile(`(?i)\b(?:src|srcset|href|action|formaction|poster|data)="([^"]*)"`)
)

// svgNamespace is the name of the SVG format; it looks like an address, but
// no browser ever loads it.
const svgNamespace = "http://www.w3.org/2000/svg"

// ownHost reports whether an address names the own computer.
func ownHost(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1")
}

// TestUILoadsNothingFromOutside: page, script and styles name no foreign
// address, load only files of the program and use one single fetch, which
// is called with paths of the own server.
func TestUILoadsNothingFromOutside(t *testing.T) {
	loads := map[string]int{}
	for _, name := range []string{"web/index.html", "web/app.js", "web/style.css"} {
		b, err := os.ReadFile(testkit.Path(t, name))
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(b), "\n") {
			at := name + ":" + strconv.Itoa(i+1)
			for _, u := range outsideURLRE.FindAllString(line, -1) {
				// "//" without a scheme is a comment in the script unless
				// it stands at the start of a string
				if strings.HasPrefix(u, "//") && !strings.ContainsAny(before(line, u), "\"'`") {
					continue
				}
				if u != svgNamespace {
					t.Errorf("%s: foreign address %q", at, u)
				}
			}
			for _, loc := range outsideLoadRE.FindAllStringIndex(line, -1) {
				what, rest := line[loc[0]:loc[1]], line[loc[1]:]
				if what == "url(" && strings.HasPrefix(rest, "#") { // a part of the same page
					continue
				}
				loads[what]++
				if what != "fetch(" || name != "web/app.js" || !strings.HasPrefix(rest, "path, ") {
					t.Errorf("%s: %q loads or sends something", at, what)
				}
			}
			if name != "web/index.html" {
				continue
			}
			for _, m := range outsideRefRE.FindAllStringSubmatch(line, -1) {
				if u, err := url.Parse(m[1]); err != nil || u.Scheme != "" || u.Host != "" {
					t.Errorf("%s: %q leads outside", at, m[0])
				}
			}
		}
	}
	if loads["fetch("] != 1 {
		t.Errorf("%d calls of fetch, want exactly the one in the helper of web/app.js", loads["fetch("])
	}
}

// before returns the one character of line before the first occurrence of s.
func before(line, s string) string {
	if i := strings.Index(line, s); i > 0 {
		return line[i-1 : i]
	}
	return ""
}

// TestTextsNameNoForeignAddress: the language files name only addresses of
// the own computer and invented ones (example), so no text leads the browser
// away.
func TestTextsNameNoForeignAddress(t *testing.T) {
	for _, name := range []string{"lang/de.json", "lang/en.json"} {
		b, err := os.ReadFile(testkit.Path(t, name))
		if err != nil {
			t.Fatal(err)
		}
		for _, u := range outsideURLRE.FindAllString(string(b), -1) {
			if p, err := url.Parse(u); !ownHost(u) && (err != nil || !strings.Contains(p.Hostname(), "example")) {
				t.Errorf("%s: foreign address %q", name, u)
			}
		}
	}
}

// outsideCalls are the names of the standard library that open a connection
// or start another program, by import path; "*" is every name of a package.
var outsideCalls = map[string][]string{
	"net": {"Dial", "DialIP", "DialTCP", "DialTimeout", "DialUDP", "DialUnix", "Dialer", "Resolver", "DefaultResolver",
		"LookupAddr", "LookupCNAME", "LookupHost", "LookupIP", "LookupMX", "LookupNS", "LookupPort", "LookupSRV", "LookupTXT",
		"ResolveIPAddr", "ResolveTCPAddr", "ResolveUDPAddr"},
	"net/http": {"Client", "DefaultClient", "DefaultTransport", "Get", "Head", "NewRequest", "NewRequestWithContext", "Post", "PostForm",
		"Transport", "RoundTripper"},
	"crypto/tls":        {"Dial", "DialWithDialer", "Dialer", "Client"},
	"net/http/httputil": {"*"}, "net/rpc": {"*"}, "net/rpc/jsonrpc": {"*"}, "net/smtp": {"*"}, "log/syslog": {"*"},
	"os/exec": {"*"}, "syscall": {"Connect", "ForkExec", "StartProcess"}, "plugin": {"*"},
}

// outsideAllowed is the only function that opens a connection: -health asks
// the program itself (checked by TestHealthAsksOnlyItself).
const outsideAllowed = "main.go:runHealth"

// outsideUses returns the names from outsideCalls that a Go file uses, by
// function ("" outside of one).
func outsideUses(t *testing.T, name string, src any) map[string][]string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	pkgs := map[string]string{} // name in the file -> import path
	for _, im := range f.Imports {
		p, _ := strconv.Unquote(im.Path.Value)
		n := p[strings.LastIndex(p, "/")+1:]
		if im.Name != nil {
			n = im.Name.Name
		}
		if _, ok := outsideCalls[p]; ok {
			pkgs[n] = p
		}
	}
	out := map[string][]string{}
	for _, d := range f.Decls {
		fn := ""
		if fd, ok := d.(*ast.FuncDecl); ok {
			fn = fd.Name.Name
		}
		ast.Inspect(d, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			x, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			for _, c := range outsideCalls[pkgs[x.Name]] {
				if c == "*" || c == sel.Sel.Name {
					out[fn] = append(out[fn], x.Name+"."+sel.Sel.Name)
				}
			}
			return true
		})
	}
	if pkgs["."] != "" { // names without the package could not be found
		out[""] = append(out[""], "import . "+pkgs["."])
	}
	return out
}

// TestProgramOpensNoConnections: no Go file of the program opens a
// connection or starts another program, except outsideAllowed. The tools for
// developers (tools/) are not part of the program.
func TestProgramOpensNoConnections(t *testing.T) {
	allowed := false
	for _, name := range testkit.ProgramFiles(t) {
		if strings.HasPrefix(name, "tools/") || strings.HasPrefix(name, "internal/testkit/") {
			continue
		}
		for fn, uses := range outsideUses(t, testkit.Path(t, name), nil) {
			if name+":"+fn == outsideAllowed {
				allowed = true
				continue
			}
			t.Errorf("%s, function %q uses %v; the program must not connect to anything outside", name, fn, uses)
		}
	}
	if !allowed {
		t.Errorf("%s not found; is the search still right?", outsideAllowed)
	}
	// the search itself finds a renamed import and a whole package
	probe := outsideUses(t, "probe.go", `package p
import (h "net/http"; "net/smtp")
func a() { h.Get("x") }
func b() { smtp.SendMail("", nil, "", nil, nil) }`)
	if len(probe["a"]) != 1 || len(probe["b"]) != 1 {
		t.Errorf("probe not found: %v", probe)
	}
}

// TestHealthAsksOnlyItself: the address -health asks is the one the program
// itself listens on; without a host it is the own computer.
func TestHealthAsksOnlyItself(t *testing.T) {
	for addr, want := range map[string]string{
		"127.0.0.1:8080": "http://127.0.0.1:8080/api/v1/health", ":8080": "http://127.0.0.1:8080/api/v1/health",
		"0.0.0.0:80": "http://127.0.0.1:80/api/v1/health", "[::]:8080": "http://[::1]:8080/api/v1/health",
		"192.0.2.7:443": "http://192.0.2.7:443/api/v1/health"} {
		if got, err := healthURL(addr, false); err != nil || got != want {
			t.Errorf("%s: %s %v, want %s", addr, got, err, want)
		}
	}
}
