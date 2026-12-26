package gateway

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func request(g *Gateway, method, raw string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	g.ServeHTTP(w, httptest.NewRequest(method, raw, nil))
	return w
}

func TestPortalAndPolicy(t *testing.T) {
	g := New()
	calls := 0
	g.read = func(_ context.Context, target string) (string, error) {
		calls++
		if target != "https://example.org/news" {
			t.Fatal(target)
		}
		return `<script>text</script>`, nil
	}
	if g.Connect() {
		t.Fatal("empty list")
	}
	for _, alias := range []string{"http://retronet.test/", "http://neo98.test/"} {
		if w := request(g, "GET", alias); w.Code != 200 || !strings.Contains(w.Body.String(), "disconnected") {
			t.Fatal(alias)
		}
	}
	const allowed = "http://example.org/news"
	if !g.Approve("https://Example.org/news") || !g.Approve("https://example.org/news") || g.Count() != 1 {
		t.Fatal("approval")
	}
	if request(g, "GET", allowed).Code != 403 || !g.Connect() {
		t.Fatal("connection")
	}
	for _, raw := range []string{"/", "http://unknown.example/", "http://example.org/", "http://example.org/news?q=1", "http://example.org:80/news", "http://example.org/%6eews", "http://user@example.org/news", "https://example.org/news", "http://127.0.0.1/"} {
		if w := request(g, "GET", raw); w.Code != 403 {
			t.Errorf("unexpected access: %s", raw)
		}
	}
	for _, method := range []string{"CONNECT", "OPTIONS", "POST", "PUT", "DELETE"} {
		if request(g, method, allowed).Code != 403 {
			t.Fatal(method)
		}
	}
	if request(g, "HEAD", allowed).Code != 200 || calls != 0 {
		t.Fatal("unexpected fetch")
	}
	w := request(g, "GET", allowed)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "&lt;script&gt;") || strings.Contains(w.Body.String(), "<script>") {
		t.Fatal("text escaping")
	}
	if request(g, "GET", allowed).Code != 429 || calls != 1 {
		t.Fatal("throttle")
	}
	g.Disconnect(false)
	if request(g, "GET", allowed).Code != 403 || !g.Connect() {
		t.Fatal("disconnect")
	}
	g.Disconnect(true)
	if g.Connect() || g.Count() != 0 {
		t.Fatal("clear")
	}
}

func TestDisconnectCancelsRead(t *testing.T) {
	g := New()
	g.Approve("https://example.org/")
	g.Connect()
	started := make(chan struct{})
	done := make(chan int, 1)
	g.read = func(ctx context.Context, _ string) (string, error) {
		close(started)
		<-ctx.Done()
		return "", ctx.Err()
	}
	go func() { done <- request(g, "GET", "http://example.org/").Code }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("did not start")
	}
	g.Disconnect(false)
	select {
	case status := <-done:
		if status != 502 {
			t.Fatal(status)
		}
	case <-time.After(time.Second):
		t.Fatal("did not cancel")
	}
}

func TestApproval(t *testing.T) {
	for _, s := range []string{"http://example.org/", "https://localhost/", "https://127.0.0.1/", "https://[::1]/", "https://a.test/", "https://a.local/", "https://user@example.org/", "https://example.org:443/", "https://example.org/../", "https://example.org/%2f", "https://example.org/?", "https://example.org/#", "https://*.example.org/", "https://é.example.org/"} {
		if page(s) != "" {
			t.Error(s)
		}
	}
}

func TestAddresses(t *testing.T) {
	good := netip.MustParseAddr("93.184.216.34")
	for _, s := range []string{"127.0.0.1", "10.0.0.1", "192.168.1.1", "172.16.0.1", "100.64.0.1", "169.254.1.1", "192.0.2.1", "198.18.0.1", "203.0.113.1", "0.0.0.0", "224.0.0.1", "240.0.0.1", "::1", "::ffff:127.0.0.1"} {
		if _, err := destination([]netip.Addr{good, netip.MustParseAddr(s)}, nil); err == nil {
			t.Error(s)
		}
	}
	if addr, err := destination([]netip.Addr{netip.MustParseAddr("::ffff:93.184.216.34")}, nil); err != nil || addr != "93.184.216.34:443" {
		t.Fatal(addr)
	}
	_, network, _ := net.ParseCIDR("93.184.216.0/24")
	if _, err := destination([]netip.Addr{good}, []net.Addr{network}); err == nil {
		t.Fatal("on-link")
	}
}

func TestTranslation(t *testing.T) {
	read := func(status int, typ, body string) (string, error) {
		return translate(&http.Response{StatusCode: status, Header: http.Header{"Content-Type": {typ}}, Body: io.NopCloser(strings.NewReader(body))})
	}
	text, err := read(200, "text/html; charset=UTF-8", `<style>hidden</style><script>hidden</script><img src="hidden"><p>Fish &amp; chips</p>`)
	if err != nil || strings.TrimSpace(text) != "Fish & chips" {
		t.Fatal(text, err)
	}
	for _, tc := range []struct {
		status    int
		typ, body string
	}{
		{302, "text/html", ""}, {200, "application/octet-stream", ""}, {200, "text/html; charset=utf-7", ""}, {200, "text/plain", string([]byte{255})}, {200, "text/plain", strings.Repeat("x", maxBody+1)},
	} {
		if _, err := read(tc.status, tc.typ, tc.body); err == nil {
			t.Fatal(tc.typ)
		}
	}
}
