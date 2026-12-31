package domain

import "regexp"

var mention = regexp.MustCompile(`(?:^|[^\p{L}\p{N}_@.\-])@([\p{L}\p{N}_\-]+(?:\.[\p{L}\p{N}_\-]+)*)`)

// Mentions extracts name tokens, ignoring email addresses and trailing punctuation.
func Mentions(body string) []string {
	var names []string
	for _, match := range mention.FindAllStringSubmatch(body, -1) {
		names = append(names, match[1])
	}
	return names
}
