package domain

// CanRestoreAgent refuses to turn a revoked AI member back on.
// Revoking deletes the token's usefulness; a new agent is a new token.
func CanRestoreAgent(kind string, enabling, tokenEnabled bool) *Violation {
	if kind == "agent" && enabling && !tokenEnabled {
		return &Violation{Code: CodeStatusNotAllowed, Message: "a revoked agent cannot be restored"}
	}
	return nil
}
