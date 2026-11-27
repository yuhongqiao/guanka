package domain

import "strings"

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
