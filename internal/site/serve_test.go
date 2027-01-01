package site

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func served(t *testing.T) (map[string][]byte, http.Handler) {
	t.Helper()
	files := build(t)
	fsys := fstest.MapFS{}
	for name, data := range files {
		fsys[name] = &fstest.MapFile{Data: data}
	}
	h, err := Handler(fsys)
	if err != nil {
		t.Fatal(err)
	}
	return files, h
}

func get(h http.Handler, method, url string) *http.Response {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, url, nil))
	return w.Result()
}

const (
	forever = "public, max-age=31536000, immutable"
	policy  = "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' blob: data:; media-src 'self' blob:; connect-src 'self' https://huggingface.co https://*.hf.co; worker-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'; require-trusted-types-for 'script'"
)

func TestHeadersOfEveryFile(t *testing.T) {
	files, h := served(t)
	always := map[string]string{
		"Content-Security-Policy":      policy,
		"Cross-Origin-Opener-Policy":   "same-origin",
		"Cross-Origin-Resource-Policy": "same-origin",
		"Referrer-Policy":              "no-referrer",
		"X-Content-Type-Options":       "nosniff",
		"X-Frame-Options":              "DENY",
		"Permissions-Policy":           "camera=(), microphone=(self), geolocation=()",
		"Strict-Transport-Security":    "max-age=31536000",
	}
	paths := map[string]string{"/": "index.html", "/editor/": "editor/index.html"}
	for name := range files {
		if name != "_headers" {
			paths["/"+name] = name
		}
	}
	for url, name := range paths {
		res := get(h, http.MethodGet, "http://127.0.0.1:8080"+url)
		body, _ := io.ReadAll(res.Body)
		if res.StatusCode != http.StatusOK || string(body) != string(files[name]) {
			t.Errorf("%s: status %d, %d bytes; want the %d of %s", url, res.StatusCode, len(body), len(files[name]), name)
			continue
		}
		for k, want := range always {
			if got := res.Header.Get(k); got != want {
				t.Errorf("%s: %s: %q", url, k, got)
			}
		}
		cache, typ := "", types[name[strings.LastIndex(name, "."):]]
		switch {
		case strings.HasSuffix(name, ".html"):
			cache = "no-cache"
		case strings.HasSuffix(name, ".wasm"), strings.HasSuffix(name, ".js"), strings.HasSuffix(name, ".json"), strings.HasSuffix(name, ".png"), strings.HasSuffix(name, ".gif"), strings.HasSuffix(name, ".svg"), strings.HasSuffix(name, ".ico"):
			cache = forever
		}
		// One value each: a header that two rules set would be sent twice.
		if got := res.Header.Get("Cache-Control"); got != cache {
			t.Errorf("%s: Cache-Control: %q, want %q", url, got, cache)
		}
		if got := res.Header.Get("Content-Type"); got != typ || typ == "" {
			t.Errorf("%s: Content-Type: %q, want %q", url, got, typ)
		}
		if got := res.Header.Get("X-Robots-Tag"); got != "" {
			t.Errorf("%s: X-Robots-Tag: %q on the site's own address", url, got)
		}
	}
}

func TestHeadersByHost(t *testing.T) {
	rules, err := ParseHeaders(build(t)["_headers"])
	if err != nil {
		t.Fatal(err)
	}
	for host, want := range map[string]string{"ssve.org": "", "ssve.pages.dev": "noindex", "feature-x.ssve.pages.dev": "", "pages.dev": "", "ssve.pages.dev.example.com": ""} {
		h := http.Header{}
		rules.Apply(h, host, "/editor/")
		if got := h.Get("X-Robots-Tag"); got != want {
			t.Errorf("%s: X-Robots-Tag: %q, want %q", host, got, want)
		}
	}
}

func TestMissingPages(t *testing.T) {
	files, h := served(t)
	for _, url := range []string{"/nope", "/editor/nope.js", "/_headers", "/editor/../../etc/passwd", "/%2e%2e/%2e%2e/etc/passwd", "/index.html/x"} {
		res := get(h, http.MethodGet, "http://ssve.org"+url)
		body, _ := io.ReadAll(res.Body)
		if res.StatusCode != http.StatusNotFound || string(body) != string(files["404.html"]) {
			t.Errorf("%s: status %d, %d bytes", url, res.StatusCode, len(body))
		}
		if res.Header.Get("Content-Security-Policy") != policy || res.Header.Get("Content-Type") != "text/html; charset=utf-8" {
			t.Errorf("%s: headers %v", url, res.Header)
		}
	}
	if res := get(h, http.MethodGet, "http://ssve.org/editor"); res.StatusCode != http.StatusMovedPermanently || res.Header.Get("Location") != "/editor/" {
		t.Errorf("/editor: %d to %q", res.StatusCode, res.Header.Get("Location"))
	}
	if res := get(h, http.MethodPost, "http://ssve.org/"); res.StatusCode != http.StatusMethodNotAllowed || res.Header.Get("Allow") != "GET, HEAD" {
		t.Errorf("POST: %d", res.StatusCode)
	}
	res := get(h, http.MethodHead, "http://ssve.org/nope")
	if body, _ := io.ReadAll(res.Body); res.StatusCode != http.StatusNotFound || len(body) != 0 {
		t.Errorf("HEAD of a missing page: %d, %d bytes", res.StatusCode, len(body))
	}
}

// The root has two more names than "/": no path at all, which is what a
// request for the origin alone carries, and paths that come to nothing
// ("/.", "/x/.."). None of them may be answered with a redirect to "//",
// which a browser reads as the name of another host.
func TestRootByItsOtherNames(t *testing.T) {
	files, h := served(t)
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "http://ssve.org/", nil)
	r.URL.Path = ""
	h.ServeHTTP(w, r)
	res := w.Result()
	if body, _ := io.ReadAll(res.Body); res.StatusCode != http.StatusOK || string(body) != string(files["index.html"]) {
		t.Errorf("no path: status %d, %d bytes, to %q", res.StatusCode, len(body), res.Header.Get("Location"))
	}
	if got := res.Header.Get("Cache-Control"); got != "no-cache" || res.Header.Get("Content-Security-Policy") != policy {
		t.Errorf("no path: the headers of the root are not sent: Cache-Control %q", got)
	}
	for _, url := range []string{"/.", "/editor/..", "/./."} {
		res := get(h, http.MethodGet, "http://ssve.org"+url)
		if res.StatusCode != http.StatusMovedPermanently || res.Header.Get("Location") != "/" {
			t.Errorf("%s: %d to %q, want a redirect to /", url, res.StatusCode, res.Header.Get("Location"))
		}
	}
	if res := get(h, http.MethodGet, "http://ssve.org/editor/."); res.StatusCode != http.StatusMovedPermanently || res.Header.Get("Location") != "/editor/" {
		t.Errorf("/editor/.: %d to %q", res.StatusCode, res.Header.Get("Location"))
	}
}

func TestRanges(t *testing.T) {
	_, h := served(t)
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "http://ssve.org/robots.txt", nil)
	r.Header.Set("Range", "bytes=0-9")
	h.ServeHTTP(w, r)
	if res := w.Result(); res.StatusCode != http.StatusPartialContent || w.Body.String() != "User-agent" {
		t.Errorf("status %d, body %q", res.StatusCode, w.Body.String())
	}
}

func TestParseHeaders(t *testing.T) {
	rules, err := ParseHeaders([]byte("# a comment\n/*\n  A: 1\n  B: one: two\n\n/x/:name.txt\n\tA: 2\n  ! B\n/x/*\n  C: 3\n"))
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]map[string]string{
		"/y":         {"A": "1", "B": "one: two", "C": ""},
		"/x/a.txt":   {"A": "1, 2", "B": "", "C": "3"},
		"/x/a/b.txt": {"A": "1", "B": "one: two", "C": "3"},
	} {
		h := http.Header{"A": {"default"}}
		rules.Apply(h, "example.com", path)
		for k, v := range want {
			if got := h.Get(k); got != v {
				t.Errorf("%s: %s: %q, want %q", path, k, got, v)
			}
		}
	}
	for _, bad := range []string{"  A: 1\n", "x\n  A: 1\n", "/a\n  A\n", "/a\n  A:\n", "/a\n  : 1\n", "/a/*/b/*\n  A: 1\n", "/a\n  A B: 1\n"} {
		if _, err := ParseHeaders([]byte(bad)); err == nil {
			t.Errorf("ParseHeaders(%q) found nothing wrong", bad)
		}
	}
}

func TestHandlerNeedsHeaders(t *testing.T) {
	if _, err := Handler(fstest.MapFS{"index.html": {Data: []byte("x")}}); err == nil {
		t.Error("a site with no _headers was served")
	}
	if _, err := Handler(fstest.MapFS{"_headers": {Data: []byte("nonsense\n")}}); err == nil {
		t.Error("a site with a broken _headers was served")
	}
}

func TestPermissionsPolicyAllowsSelfMicrophone(t *testing.T) {
	_, h := served(t)
	for _, url := range []string{"/", "/editor/"} {
		res := get(h, http.MethodGet, "https://ssve.org"+url)
		pp := res.Header.Get("Permissions-Policy")
		if strings.Contains(pp, "microphone=()") {
			t.Errorf("%s: Permissions-Policy blocks microphone: %q", url, pp)
		}
		if !strings.Contains(pp, "microphone=(self)") {
			t.Errorf("%s: Permissions-Policy does not allow microphone=(self): %q", url, pp)
		}
	}
}

// The speech recognizer of Auto-caption downloads a language pack only from
// Hugging Face, which sends the file on to its CDN: the policy lets the
// page connect to those two and to nowhere else but itself.
func TestContentSecurityPolicyLetsSpeechModelsIn(t *testing.T) {
	_, h := served(t)
	for _, url := range []string{"/", "/editor/", "/editor/asr-models.json"} {
		res := get(h, http.MethodGet, "https://ssve.org"+url)
		csp := res.Header.Get("Content-Security-Policy")
		if !strings.Contains(csp, "connect-src 'self' https://huggingface.co https://*.hf.co;") {
			t.Errorf("%s: connect-src is not 'self' and Hugging Face: %q", url, csp)
		}
		// Nothing else is loosened.
		for _, want := range []string{"default-src 'self'", "script-src 'self' 'wasm-unsafe-eval'", "worker-src 'self'", "require-trusted-types-for 'script'", "object-src 'none'"} {
			if !strings.Contains(csp, want) {
				t.Errorf("%s: the policy lost %s", url, want)
			}
		}
		if strings.Contains(csp, "unsafe-eval'") && !strings.Contains(csp, "'wasm-unsafe-eval'") || strings.Count(csp, "connect-src") != 1 {
			t.Errorf("%s: the policy is loosened: %q", url, csp)
		}
	}
}
