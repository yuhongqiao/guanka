package httpapi

import (
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"

	"guanka/internal/app"
	"guanka/internal/config"
)

type httpRequestKey struct{}
type currentUserKey struct{}

// Deps is everything an HTTP module needs. `guanka openapi` passes the zero value
// and does not open a database.
type Deps struct {
	Shutdown <-chan struct{}
	Service  *app.Service
	Config   config.Config
	Logger   *slog.Logger
}

func (d Deps) service() (*app.Service, error) {
	if d.Service == nil {
		return nil, errNoService
	}
	return d.Service, nil
}

var errNoService = errors.New("application service is not configured")

func (d Deps) publicURL() string {
	return strings.TrimRight(d.Config.PublicURL, "/")
}

func (d Deps) secureCookie() bool {
	return strings.HasPrefix(strings.ToLower(d.Config.PublicURL), "https://")
}

func (d Deps) proxies() []*net.IPNet {
	var out []*net.IPNet
	for _, part := range strings.Split(d.Config.TrustedProxies, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if !strings.Contains(part, "/") {
			ip := net.ParseIP(part)
			if ip == nil {
				continue
			}
			bits := 32
			if ip.To4() == nil {
				bits = 128
			}
			out = append(out, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
			continue
		}
		_, network, err := net.ParseCIDR(part)
		if err == nil {
			out = append(out, network)
		}
	}
	return out
}

// ClientIP returns the caller address. When the peer is a trusted proxy, it walks
// X-Forwarded-For from the right and stops at the first value that is not a trusted
// proxy. An entry that is not an IP ends the walk and the peer address is used.
func (d Deps) ClientIP(r *http.Request) string {
	if r == nil {
		return "unknown"
	}
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || peer == "" {
		peer = r.RemoteAddr
	}
	if peer == "" {
		return "unknown"
	}
	if !d.trusted(peer) {
		return peer
	}
	var parts []string
	for _, value := range r.Header.Values("X-Forwarded-For") {
		for _, part := range strings.Split(value, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				parts = append(parts, part)
			}
		}
	}
	for i := len(parts) - 1; i >= 0; i-- {
		addr, err := netip.ParseAddr(parts[i])
		if err != nil {
			return peer
		}
		if !d.trusted(addr.String()) {
			return addr.String()
		}
	}
	return peer
}

func (d Deps) trusted(raw string) bool {
	ip := net.ParseIP(raw)
	if ip == nil {
		return false
	}
	for _, network := range d.proxies() {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

func (d Deps) SessionCookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name: "guanka_session", Value: value, Path: "/", HttpOnly: true,
		Secure: d.secureCookie(), SameSite: http.SameSiteLaxMode, MaxAge: maxAge,
	}
}
