package domain

import (
	"net/url"
	"strings"
)

// AcceptArtifactLink reports whether a review link may be stored and later opened.
// Only http and https are accepted, so a javascript: link cannot run as the approver.
func AcceptArtifactLink(raw string) bool {
	return httpURL(raw)
}

// AcceptDocPath allows a relative document path, or an http(s) URL.
// Any other scheme, including javascript:, is refused.
func AcceptDocPath(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return true
	}
	if strings.Contains(raw, ":") || strings.HasPrefix(raw, "//") {
		return httpURL(raw)
	}
	return !strings.ContainsAny(raw, "\r\n")
}

// PrototypePreviewLink reports whether link has the same origin as the prototype
// preview service. An empty prototype address never matches, so an unset
// PROTOTYPE_URL does not reject links. Scheme and host are compared
// case-insensitively, and the default port (80 or 443) matches an omitted port.
func PrototypePreviewLink(link, prototypeURL string) bool {
	if strings.TrimSpace(prototypeURL) == "" {
		return false
	}
	return sameOrigin(link, prototypeURL)
}

func sameOrigin(left, right string) bool {
	a, aok := originOf(left)
	b, bok := originOf(right)
	return aok && bok && a == b
}

func originOf(raw string) (string, bool) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", false
	}
	host := strings.ToLower(parsed.Hostname())
	port := parsed.Port()
	switch {
	case port == "" && parsed.Scheme == "http":
		port = "80"
	case port == "" && parsed.Scheme == "https":
		port = "443"
	}
	if (parsed.Scheme == "http" && port == "80") || (parsed.Scheme == "https" && port == "443") {
		return parsed.Scheme + "://" + host, true
	}
	return parsed.Scheme + "://" + host + ":" + port, true
}

func httpURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	lower := strings.ToLower(raw)
	if strings.HasPrefix(lower, "https://") {
		return len(raw) > len("https://")
	}
	if strings.HasPrefix(lower, "http://") {
		return len(raw) > len("http://")
	}
	return false
}
