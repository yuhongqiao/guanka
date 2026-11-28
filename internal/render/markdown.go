// Package render turns Markdown into HTML that is safe to show in the browser.
package render

import (
	"bytes"

	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer/html"
)

// markdown allows raw HTML so the sanitizer, not the renderer, decides what
// stays. goldmark.Markdown is safe to use from several goroutines.
var markdown = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithRendererOptions(html.WithUnsafe()),
)

// policy is bluemonday's user-content policy: links and images stay, scripts
// and event handlers do not. It is not modified after init.
var policy = bluemonday.UGCPolicy()

// HTML renders Markdown and returns HTML with scripts, event handlers, and
// javascript: links removed.
func HTML(source string) (string, error) {
	var buf bytes.Buffer
	if err := markdown.Convert([]byte(source), &buf); err != nil {
		return "", err
	}
	return policy.Sanitize(buf.String()), nil
}
