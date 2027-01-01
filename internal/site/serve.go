package site

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strings"
	"time"
)

// rule is one entry of a _headers file: the headers for the requests its
// pattern matches.
type rule struct {
	pattern  string
	re       *regexp.Regexp
	absolute bool // the pattern is a whole address, not a path
	set      [][2]string
	unset    []string
}

// Headers are the rules of a _headers file, in the order of the file.
type Headers []rule

var placeholder = regexp.MustCompile(`^:[A-Za-z]\w*`)

// compile turns a pattern of a _headers file into what matches it: "*"
// stands for anything, at most once, and ":name" for one part of a path or
// of a host name.
func compile(pattern string) (*regexp.Regexp, error) {
	rest, host := pattern, false
	var b strings.Builder
	b.WriteString("^")
	if strings.HasPrefix(rest, "https://") {
		b.WriteString("https://")
		rest, host = rest[len("https://"):], true
	}
	splats := 0
	for rest != "" {
		switch {
		case rest[0] == '*':
			if splats++; splats > 1 {
				return nil, errors.New(`more than one "*"`)
			}
			b.WriteString(".*")
			rest = rest[1:]
		case rest[0] == ':' && placeholder.MatchString(rest):
			if host {
				b.WriteString(`[^/.]+`)
			} else {
				b.WriteString(`[^/]+`)
			}
			rest = rest[len(placeholder.FindString(rest)):]
		default:
			if rest[0] == '/' {
				host = false
			}
			b.WriteString(regexp.QuoteMeta(rest[:1]))
			rest = rest[1:]
		}
	}
	b.WriteString("$")
	return regexp.Compile(b.String())
}

// ParseHeaders reads a _headers file as Cloudflare Pages does: a pattern on
// a line of its own, a path or an address starting with https://, and under
// it, indented, the headers of the requests it matches. "! Name" takes a
// header away. Lines starting with # are comments.
func ParseHeaders(data []byte) (Headers, error) {
	var rules Headers
	sc := bufio.NewScanner(bytes.NewReader(data))
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		text := strings.TrimSpace(line)
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		if line[0] != ' ' && line[0] != '\t' {
			if !strings.HasPrefix(text, "/") && !strings.HasPrefix(text, "https://") {
				return nil, fmt.Errorf("site: _headers line %d: a pattern starts with / or https://", n)
			}
			re, err := compile(text)
			if err != nil {
				return nil, fmt.Errorf("site: _headers line %d: %w", n, err)
			}
			rules = append(rules, rule{pattern: text, re: re, absolute: strings.HasPrefix(text, "https://")})
			continue
		}
		if len(rules) == 0 {
			return nil, fmt.Errorf("site: _headers line %d: a header before any pattern", n)
		}
		r := &rules[len(rules)-1]
		if name, ok := strings.CutPrefix(text, "!"); ok {
			r.unset = append(r.unset, strings.TrimSpace(name))
			continue
		}
		name, value, ok := strings.Cut(text, ":")
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		if !ok || name == "" || value == "" || strings.ContainsAny(name, " \t") {
			return nil, fmt.Errorf("site: _headers line %d: want \"Name: value\"", n)
		}
		r.set = append(r.set, [2]string{name, value})
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("site: _headers: %w", err)
	}
	return rules, nil
}

// Apply sets on h the headers for a request of a path on a host: those of
// every rule that matches, in order. The first rule to name a header
// replaces what h had; a later one adds its value to it, after a comma.
func (rules Headers) Apply(h http.Header, host, urlPath string) {
	named := map[string]bool{}
	for _, r := range rules {
		subject := urlPath
		if r.absolute {
			subject = "https://" + host + urlPath
		}
		if !r.re.MatchString(subject) {
			continue
		}
		for _, name := range r.unset {
			h.Del(name)
		}
		for _, kv := range r.set {
			key := http.CanonicalHeaderKey(kv[0])
			if had := h.Get(key); named[key] && had != "" {
				h.Set(key, had+", "+kv[1])
			} else {
				h.Set(key, kv[1])
			}
			named[key] = true
		}
	}
}

// types are the content types of the files of the site.
var types = map[string]string{
	".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8",
	".wasm": "application/wasm", ".json": "application/json", ".webmanifest": "application/manifest+json",
	".txt": "text/plain; charset=utf-8", ".xml": "application/xml", ".svg": "image/svg+xml", ".png": "image/png", ".gif": "image/gif", ".ico": "image/x-icon",
}

// Handler serves a built site as its host does: index.html for a folder,
// 404.html with status 404 for what is not there, and the headers of the
// site's _headers file. It is how the site is tried on one's own machine;
// it is not what serves ssve.org.
func Handler(fsys fs.FS) (http.Handler, error) {
	data, err := fs.ReadFile(fsys, "_headers")
	if err != nil {
		return nil, fmt.Errorf("site: %w", err)
	}
	rules, err := ParseHeaders(data)
	if err != nil {
		return nil, err
	}
	return &handler{fsys: fsys, rules: rules}, nil
}

type handler struct {
	fsys  fs.FS
	rules Headers
}

// find returns the file to serve for a path, and whether the path is a
// folder asked for without its final slash.
func (h *handler) find(urlPath string) (name string, folder bool) {
	name = strings.TrimPrefix(path.Clean("/"+urlPath), "/")
	if name == "" {
		name = "."
	}
	st, err := fs.Stat(h.fsys, name)
	if err != nil || name == "_headers" {
		return "", false
	}
	if !st.IsDir() {
		return name, false
	}
	if !strings.HasSuffix(urlPath, "/") {
		return "", true
	}
	name = path.Join(name, "index.html")
	if st, err := fs.Stat(h.fsys, name); err != nil || st.IsDir() {
		return "", false
	}
	return name, false
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	// A request for the origin alone ("GET http://host") has no path: it
	// asks for the root, as one for "/" does.
	urlPath := r.URL.Path
	if urlPath == "" {
		urlPath = "/"
	}
	name, folder := h.find(urlPath)
	if folder {
		// A folder's address ends in a slash, and the root's is the slash
		// alone: "//" would be read as the name of another host.
		to := path.Clean("/" + urlPath)
		if to != "/" {
			to += "/"
		}
		http.Redirect(w, r, to, http.StatusMovedPermanently)
		return
	}
	status := http.StatusOK
	if name == "" {
		name, status = "404.html", http.StatusNotFound
	}
	f, err := h.fsys.Open(name)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	defer f.Close()

	head := w.Header()
	if t, ok := types[path.Ext(name)]; ok {
		head.Set("Content-Type", t)
	} else {
		head.Set("Content-Type", "application/octet-stream")
	}
	h.rules.Apply(head, r.Host, urlPath)
	if rs, ok := f.(io.ReadSeeker); ok && status == http.StatusOK {
		http.ServeContent(w, r, "", time.Time{}, rs) // answers ranges, which a browser asks of media
		return
	}
	w.WriteHeader(status)
	if r.Method == http.MethodGet {
		_, _ = io.Copy(w, f)
	}
}
