// Package gateway implements a local portal and an opt-in, text-only web reader.
package gateway

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const Address = "127.0.0.1:18998"
const portal = "retronet.test"

type reader func(context.Context, string) (string, error)

type Gateway struct {
	mu      sync.Mutex
	pages   []string
	session context.Context
	stop    context.CancelFunc
	next    time.Time
	read    reader
}

func New() *Gateway { return &Gateway{read: fetch} }

var label = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
var suffix = regexp.MustCompile(`^[a-z]{2,63}$`)
var path = regexp.MustCompile(`^/[a-zA-Z0-9._~/-]*$`)

func ascii(s string) bool {
	for i := range s {
		if s[i] >= 128 {
			return false
		}
	}
	return true
}

// Accept exact public page names, not origin wildcards or URL parameters.
func page(raw string) string {
	if len(raw) > 512 || !ascii(raw) || !strings.HasPrefix(raw, "https://") || strings.ContainsAny(raw, "?#%@\\") {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || strings.Contains(u.Host, ":") || len(u.Host) > 253 {
		return ""
	}
	host := strings.ToLower(u.Host)
	parts := strings.Split(host, ".")
	if len(parts) < 2 || !suffix.MatchString(parts[len(parts)-1]) {
		return ""
	}
	for _, item := range parts {
		if !label.MatchString(item) {
			return ""
		}
	}
	switch parts[len(parts)-1] {
	case "test", "local", "invalid", "localhost", "internal", "home", "lan", "onion", "arpa", "example":
		return ""
	}
	p := u.Path
	if p == "" {
		p = "/"
	}
	if !path.MatchString(p) || strings.Contains(p, "//") {
		return ""
	}
	for _, item := range strings.Split(p, "/") {
		if item == "." || item == ".." {
			return ""
		}
	}
	return "https://" + host + p
}

// Approve is called only by the native UI. No HTTP route changes policy.
func (g *Gateway) Approve(raw string) bool {
	target := page(raw)
	if target == "" {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, p := range g.pages {
		if p == target {
			return true
		}
	}
	if len(g.pages) >= 32 {
		return false
	}
	g.pages = append(g.pages, target)
	return true
}

func (g *Gateway) Count() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.pages)
}

func (g *Gateway) Connect() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.pages) == 0 {
		return false
	}
	if g.session == nil {
		g.session, g.stop = context.WithCancel(context.Background())
	}
	return true
}

func (g *Gateway) Disconnect(clear bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.stop != nil {
		g.stop()
	}
	g.session, g.stop = nil, nil
	if clear {
		g.pages = nil
	}
}

func (g *Gateway) index() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	var b strings.Builder
	b.WriteString("<h1>RetroNet</h1><p>Local portal: online</p>")
	if g.session == nil {
		return b.String() + "<p>Web reader: disconnected</p>"
	}
	b.WriteString("<p>Web reader: connected</p><ul>")
	for _, p := range g.pages {
		fmt.Fprintf(&b, `<li><a href="http://%s">%s</a></li>`, html.EscapeString(strings.TrimPrefix(p, "https://")), html.EscapeString(p))
	}
	return b.String() + "</ul>"
}

func (g *Gateway) lookup(r *http.Request) (string, int) {
	u := r.URL
	if (r.Method != "GET" && r.Method != "HEAD") || r.ContentLength != 0 || len(r.TransferEncoding) != 0 ||
		!strings.HasPrefix(r.RequestURI, "http://") || u.Scheme != "http" || u.User != nil || u.Opaque != "" ||
		strings.ContainsAny(r.RequestURI, "?#%\\") || len(r.RequestURI) > 512 || !ascii(u.Host) || strings.Contains(u.Host, ":") {
		return "", 403
	}
	host := strings.ToLower(u.Host)
	p := u.Path
	if p == "" {
		p = "/"
	}
	if (host == portal || host == "neo98.test") && p == "/" {
		return g.index(), 200
	}
	// Use only the stored target, never a guest-provided URL, header or body.
	g.mu.Lock()
	session := g.session
	var target string
	for _, approved := range g.pages {
		if approved == "https://"+host+p {
			target = approved
			break
		}
	}
	if session == nil || target == "" {
		g.mu.Unlock()
		return "", 403
	}
	if r.Method == "HEAD" {
		g.mu.Unlock()
		return "", 200
	}
	if time.Now().Before(g.next) {
		g.mu.Unlock()
		return "", 429
	}
	g.next = time.Now().Add(time.Second)
	g.mu.Unlock()
	ctx, cancel := context.WithTimeout(session, 10*time.Second)
	defer cancel()
	stop := context.AfterFunc(r.Context(), cancel)
	defer stop()
	text, err := g.read(ctx, target)
	if err != nil || ctx.Err() != nil {
		return "", 502
	}
	return `<p><a href="http://retronet.test/">RetroNet</a></p><h2>` + html.EscapeString(target) + "</h2><pre>" + html.EscapeString(text) + "</pre>", 200
}

func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'")
	body, status := g.lookup(r)
	if status != 200 {
		body = "<p>RetroNet: request unavailable.</p>"
	}
	w.WriteHeader(status)
	if r.Method != "HEAD" {
		fmt.Fprint(w, `<html><head><meta http-equiv="Content-Type" content="text/html; charset=utf-8"><title>RetroNet</title></head><body>`, body, "</body></html>")
	}
}
