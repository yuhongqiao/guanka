package domain

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// DefaultCriteria is the gate text from 总体方案 §9. A new project copies it
// when the administrator has not saved a replacement. The slices are new on
// every call, so a caller can edit the result without changing the defaults.
func DefaultCriteria() map[string][]string {
	return map[string][]string{
		string(PhaseRequirement): {"每条需求有编号和可检验的验收标准", "不做的事写明"},
		string(PhasePrototype):   {"每条需求都能在原型里找到对应页面", "关键流程能走通"},
		string(PhaseDesign):      {"每条需求都落到模块、接口和表", "方案里拆好了开发任务，每个任务能独立认领、有完成标准"},
		string(PhaseDevelopment): {"任务全部完成", "自测和单元测试通过", "代码已评审"},
		string(PhaseTesting):     {"用例按需求编号覆盖", "严重缺陷清零", "遗留问题有结论"},
		string(PhaseRelease):     {"生产部署完成并核验", "回滚方案演练过"},
	}
}

// ProjectCriteria returns the criteria a new project should store.
// A missing or empty phase uses the default. The result does not share
// backing arrays with stored or with the defaults, so a later edit of either
// leaves the copy alone.
func ProjectCriteria(stored map[string][]string) map[string][]string {
	defaults := DefaultCriteria()
	out := make(map[string][]string, len(defaults))
	for _, phase := range AllPhases() {
		key := string(phase)
		src := defaults[key]
		if stored != nil {
			if custom, ok := stored[key]; ok && len(custom) > 0 {
				src = custom
			}
		}
		cloned := make([]string, len(src))
		copy(cloned, src)
		out[key] = cloned
	}
	return out
}

// SignupOpen is the registration switch people actually get.
// ALLOW_SIGNUP=true forces it on. Otherwise the saved setting decides, and the default is off.
func SignupOpen(env, setting bool) bool { return env || setting }

// EmailDomainAllowed reports whether email may pass a domain list.
// An empty list allows every address when emptyAllows is true (registration)
// and denies every address when it is false (single sign-on).
// Matching is the whole host, ignoring case. A subdomain does not match.
func EmailDomainAllowed(email string, domains []string, emptyAllows bool) bool {
	cleaned, problem := NormalizeDomains(domains)
	if problem != "" {
		return false
	}
	if len(cleaned) == 0 {
		return emptyAllows
	}
	email = strings.ToLower(strings.TrimSpace(email))
	_, host, ok := strings.Cut(email, "@")
	if !ok || host == "" || strings.Contains(host, "@") {
		return false
	}
	for _, domain := range cleaned {
		if host == domain {
			return true
		}
	}
	return false
}

// DecideOIDC says whether this identity may sign in, should get a new account, or must be refused.
// A nil result means the caller may continue: create the account when exists is false and autoCreate is true,
// otherwise sign the existing account in.
func DecideOIDC(email string, domains []string, exists, active, autoCreate bool) *Violation {
	if !EmailDomainAllowed(email, domains, false) {
		return &Violation{Code: CodeOIDCDomainDenied, Message: "this email domain cannot use single sign-on"}
	}
	if !exists {
		if !autoCreate {
			return &Violation{Code: CodeOIDCUserUnknown, Message: "no account uses this email"}
		}
		return nil
	}
	if !active {
		return &Violation{Code: CodeOIDCAccountDisabled, Message: "this account is disabled"}
	}
	return nil
}

var domainName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)

// NormalizeDomains trims, lower-cases and drops blanks. The second result is a
// problem message, or empty when the list is usable. More than 20 names is refused.
func NormalizeDomains(raw []string) ([]string, string) {
	if len(raw) > 20 {
		return nil, "too many domains"
	}
	out := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, item := range raw {
		item = strings.ToLower(strings.TrimSpace(item))
		if item == "" {
			continue
		}
		if strings.Contains(item, "@") || !domainName.MatchString(item) {
			return nil, "a domain is not valid"
		}
		if seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	return out, ""
}

// InvalidName reports a field problem. An empty value is allowed. max is a rune count.
func InvalidName(location, value string, max int) (string, string) {
	value = strings.TrimSpace(value)
	if strings.ContainsAny(value, "\r\n") {
		return location, "cannot contain a new line"
	}
	if utf8.RuneCountInString(value) > max {
		return location, "is too long"
	}
	return "", ""
}

// InvalidMail reports the first problem with a mail server. The password is not checked here.
func InvalidMail(host string, port int, encryption, from string) (string, string) {
	host = strings.TrimSpace(host)
	if host == "" || strings.ContainsAny(host, " /\r\n") {
		return "body.host", "enter a host"
	}
	if port < 1 || port > 65535 {
		return "body.port", "port must be from 1 to 65535"
	}
	switch encryption {
	case "none", "starttls", "tls":
	default:
		return "body.encryption", "encryption must be none, starttls or tls"
	}
	if !simpleEmail(from) {
		return "body.from", "enter a from address"
	}
	return "", ""
}

// InvalidIssuer reports a problem with an OIDC issuer. required is true when single sign-on is on.
func InvalidIssuer(issuer string, required bool) (string, string) {
	issuer = strings.TrimSpace(issuer)
	if issuer == "" {
		if required {
			return "body.issuer", "enter the issuer address"
		}
		return "", ""
	}
	if !AcceptArtifactLink(issuer) || strings.ContainsAny(issuer, " \r\n") {
		return "body.issuer", "the issuer must be an http or https address"
	}
	return "", ""
}

// InvalidGates reports a problem with the six default gate lists.
// Every known phase must be present, each with 1 to 12 non-empty criteria.
func InvalidGates(phases map[string][]string) (string, string) {
	if len(phases) != len(AllPhases()) {
		return "body.phases", "send every phase"
	}
	for _, phase := range AllPhases() {
		items, ok := phases[string(phase)]
		if !ok {
			return "body.phases", "send every phase"
		}
		n := 0
		for _, item := range items {
			text := strings.TrimSpace(item)
			if text == "" {
				continue
			}
			n++
			if utf8.RuneCountInString(text) > 200 {
				return "body.phases", "a criterion is too long"
			}
		}
		if n == 0 {
			return "body.phases", "each phase needs a criterion"
		}
		if n > 12 {
			return "body.phases", "a phase has too many criteria"
		}
	}
	return "", ""
}

func simpleEmail(value string) bool {
	value = strings.TrimSpace(value)
	if strings.ContainsAny(value, " \t\r\n") || strings.Count(value, "@") != 1 {
		return false
	}
	name, host, ok := strings.Cut(value, "@")
	return ok && name != "" && strings.Contains(host, ".") && !strings.HasPrefix(host, ".") && !strings.HasSuffix(host, ".")
}
