package gateway

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

var denied = errors.New("destination or response not permitted")
var special = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
}

func public(ip netip.Addr) bool {
	if !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	for _, block := range special {
		if block.Contains(ip) {
			return false
		}
	}
	return true
}

func destination(ips []netip.Addr, interfaces []net.Addr) (string, error) {
	if len(ips) == 0 {
		return "", denied
	}
	for _, ip := range ips {
		ip = ip.Unmap()
		if !public(ip) {
			return "", denied
		}
		for _, iface := range interfaces {
			if network, ok := iface.(*net.IPNet); ok && network.Contains(ip.AsSlice()) {
				return "", denied
			}
		}
	}
	return net.JoinHostPort(ips[0].Unmap().String(), "443"), nil
}

func fetch(ctx context.Context, target string) (string, error) {
	if target == "" || target != page(target) {
		return "", denied
	}
	u, _ := url.Parse(target)
	// Absolute DNS name, no search suffix. Reject the whole answer on a mixed result.
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", u.Host+".")
	if err != nil {
		return "", denied
	}
	interfaces, err := net.InterfaceAddrs()
	if err != nil {
		return "", denied
	}
	addr, err := destination(ips, interfaces)
	if err != nil {
		return "", err
	}
	// One request, one pinned address. Keep the DNS name for SNI and certificate checks.
	transport := &http.Transport{
		DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: 32768,
		TLSClientConfig: &tls.Config{ServerName: u.Host, MinVersion: tls.VersionTLS12},
		DialContext: func(ctx context.Context, network, requested string) (net.Conn, error) {
			if requested != u.Host+":443" {
				return nil, denied
			}
			return (&net.Dialer{}).DialContext(ctx, "tcp4", addr)
		},
	}
	defer transport.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, "GET", target, nil)
	if err != nil {
		return "", denied
	}
	req.Header.Set("User-Agent", "RetroNet/0.1")
	req.Header.Set("Accept", "text/html, text/plain")
	// RoundTrip does not follow redirects or retain cookies.
	resp, err := transport.RoundTrip(req)
	if err != nil {
		return "", denied
	}
	defer resp.Body.Close()
	return translate(resp)
}

const maxBody = 1 << 20

func translate(resp *http.Response) (string, error) {
	if resp.StatusCode != 200 || resp.ContentLength > maxBody || resp.Header.Get("Content-Encoding") != "" {
		return "", denied
	}
	typ, params, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || (typ != "text/plain" && typ != "text/html") {
		return "", denied
	}
	switch strings.ToLower(params["charset"]) {
	case "", "utf-8", "us-ascii":
	default:
		return "", denied
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil || len(data) > maxBody || !utf8.Valid(data) {
		return "", denied
	}
	if typ == "text/plain" {
		return clean(string(data)), nil
	}
	z := html.NewTokenizer(bytes.NewReader(data))
	var b strings.Builder
	hidden := ""
	for {
		switch kind := z.Next(); kind {
		case html.ErrorToken:
			if z.Err() != io.EOF {
				return "", denied
			}
			return clean(b.String()), nil
		case html.StartTagToken, html.EndTagToken:
			end := kind == html.EndTagToken
			name, _ := z.TagName()
			tag := string(name)
			if hidden != "" {
				if end && tag == hidden {
					hidden = ""
				}
				continue
			}
			switch tag {
			case "script", "style", "iframe", "noscript":
				if !end {
					hidden = tag
				}
			case "p", "div", "br", "li", "h1", "h2", "h3", "tr", "article":
				b.WriteByte('\n')
			}
		case html.TextToken:
			if hidden == "" {
				b.Write(z.Text())
			}
		}
	}
}

// All resulting text is escaped at the HTML output boundary.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if (r < 32 && r != '\n' && r != '\t') || (r >= 127 && r <= 159) || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) {
			return -1
		}
		return r
	}, s)
}
