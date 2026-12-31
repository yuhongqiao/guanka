package domain

import "regexp"

var usernamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,31}$`)

// ValidUsername accepts canonical login names, never email addresses.
func ValidUsername(name string) bool { return usernamePattern.MatchString(name) }
