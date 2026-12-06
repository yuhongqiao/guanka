package domain

import "testing"

func TestPrototypePreviewLink(t *testing.T) {
	cases := []struct {
		name      string
		link      string
		prototype string
		want      bool
	}{
		{"same origin", "https://preview.example/p/token/index.html", "https://preview.example", true},
		{"same origin with a path on the service", "https://preview.example/app.js", "https://preview.example/p/", true},
		{"different host", "https://files.example/spec.html", "https://preview.example", false},
		{"different scheme", "http://preview.example/index.html", "https://preview.example", false},
		{"unset prototype address", "https://preview.example/index.html", "", false},
		{"blank prototype address", "https://preview.example/index.html", "  ", false},
		{"host case differs", "HTTPS://Preview.Example/p/a", "https://preview.example", true},
		{"default https port", "https://preview.example:443/p/a", "https://preview.example", true},
		{"default http port", "http://preview.example/p/a", "http://preview.example:80", true},
		{"another port", "http://preview.example:3105/p/a", "http://preview.example", false},
		{"same explicit port", "http://127.0.0.1:3105/p/a", "http://127.0.0.1:3105", true},
		{"not a url", "prototype/index.html", "https://preview.example", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := PrototypePreviewLink(tc.link, tc.prototype); got != tc.want {
				t.Fatalf("PrototypePreviewLink(%q, %q) = %v", tc.link, tc.prototype, got)
			}
		})
	}
}
