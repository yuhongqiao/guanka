package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/secret"
	"guanka/internal/store/storedb"
)

// Setting groups the background can read and write. The value is a JSON object.
const (
	SettingGeneral = "general"
	SettingAccess  = "access"
	SettingGates   = "gates"
	SettingMail    = "mail"
	SettingOIDC    = "oidc"
	SettingSignup  = "signup"
)

// SetBox installs the cipher used for sensitive setting fields.
func (s *Service) SetBox(box *secret.Box) { s.box = box }

// GeneralSettings is the name shown in the product.
type GeneralSettings struct {
	SystemName  string `json:"systemName"`
	CompanyName string `json:"companyName"`
	Saved       bool   `json:"saved"`
}

// GeneralInput is a saved name. Saved is a response field and is not part of the write.
type GeneralInput struct {
	SystemName  string `json:"systemName"`
	CompanyName string `json:"companyName"`
}

// AccessSettings is who may create a project.
type AccessSettings struct {
	AllowEveryone bool `json:"allowEveryone"`
	Saved         bool `json:"saved"`
}

// AccessInput is a saved access setting. AllowEveryone is required, so omitting it cannot turn the switch off.
type AccessInput struct {
	AllowEveryone bool `json:"allowEveryone"`
}

// GatePhase is one phase's default criteria.
type GatePhase struct {
	Phase    string   `json:"phase"`
	Criteria []string `json:"criteria"`
}

// GateSettings is the default gate copied onto a new project.
type GateSettings struct {
	Phases []GatePhase `json:"phases"`
	Saved  bool        `json:"saved"`
}

// MailSettings is the SMTP server, without the password.
type MailSettings struct {
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Encryption  string `json:"encryption"`
	Username    string `json:"username"`
	From        string `json:"from"`
	PasswordSet bool   `json:"passwordSet"`
	Saved       bool   `json:"saved"`
}

// MailInput is a saved mail server. An empty Password keeps the stored one.
type MailInput struct {
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Encryption string `json:"encryption"`
	Username   string `json:"username"`
	From       string `json:"from"`
	Password   string `json:"password,omitempty"`
}

// OIDCSettings is the single sign-on client, without the secret.
type OIDCSettings struct {
	Enabled          bool     `json:"enabled"`
	Issuer           string   `json:"issuer"`
	ClientID         string   `json:"clientId"`
	ClientSecretSet  bool     `json:"clientSecretSet"`
	SecretUnreadable bool     `json:"secretUnreadable"`
	ButtonText       string   `json:"buttonText"`
	EmailDomains     []string `json:"emailDomains"`
	AutoCreate       bool     `json:"autoCreate"`
	CallbackURL      string   `json:"callbackUrl"`
	Saved            bool     `json:"saved"`
}

// OIDCInput is a saved single sign-on client. An empty ClientSecret keeps the stored one.
type OIDCInput struct {
	Enabled      bool     `json:"enabled"`
	Issuer       string   `json:"issuer"`
	ClientID     string   `json:"clientId"`
	ClientSecret string   `json:"clientSecret,omitempty"`
	ButtonText   string   `json:"buttonText"`
	EmailDomains []string `json:"emailDomains"`
	AutoCreate   bool     `json:"autoCreate"`
}

// SignupSettings is who may register. ForcedByEnv means ALLOW_SIGNUP=true and the switch cannot be turned off.
type SignupSettings struct {
	AllowSignup  bool     `json:"allowSignup"`
	EmailDomains []string `json:"emailDomains"`
	ForcedByEnv  bool     `json:"forcedByEnv"`
	Saved        bool     `json:"saved"`
}

// SignupInput is a saved registration setting.
type SignupInput struct {
	AllowSignup  bool     `json:"allowSignup"`
	EmailDomains []string `json:"emailDomains"`
}

// AuthOptions is what the login page needs before anyone has signed in.
type AuthOptions struct {
	SignupEmailRequired bool   `json:"signupEmailRequired,omitempty"`
	AllowSignup         bool   `json:"allowSignup"`
	OIDCEnabled         bool   `json:"oidcEnabled"`
	OIDCButtonText      string `json:"oidcButtonText"`
	SystemName          string `json:"systemName"`
}

// PutSettings replaces one group. Sensitive strings are encrypted before they are stored.
// Typed saves are preferred. This remains for callers that already pass a map, such as the access switch.
func (s *Service) PutSettings(ctx context.Context, actor Actor, group string, value map[string]any) error {
	if !knownGroup(group) {
		return invalid("path.group", "unknown settings group")
	}
	if value == nil {
		value = map[string]any{}
	}
	sealed, err := sealSecrets(s.box, value)
	if err != nil {
		return err
	}
	return s.writeSetting(ctx, actor, group, sealed, map[string]any{"group": group})
}

// GeneralSettings returns the saved names. Saved is false when nothing has been stored.
func (s *Service) ReadGeneral(ctx context.Context, actor Actor) (GeneralSettings, error) {
	var stored generalStored
	saved, err := s.readAdmin(ctx, actor, SettingGeneral, &stored)
	if err != nil || !saved {
		return GeneralSettings{}, err
	}
	return GeneralSettings{SystemName: stored.SystemName, CompanyName: stored.CompanyName, Saved: true}, nil
}

// SaveGeneral stores the product and company names.
func (s *Service) SaveGeneral(ctx context.Context, actor Actor, in GeneralInput) error {
	in.SystemName, in.CompanyName = trim(in.SystemName), trim(in.CompanyName)
	if loc, msg := domain.InvalidName("body.systemName", in.SystemName, 80); loc != "" {
		return invalid(loc, msg)
	}
	if loc, msg := domain.InvalidName("body.companyName", in.CompanyName, 80); loc != "" {
		return invalid(loc, msg)
	}
	return s.writeSetting(ctx, actor, SettingGeneral, generalStored(in), map[string]any{
		"group": SettingGeneral, "systemName": in.SystemName, "companyName": in.CompanyName,
	})
}

// ReadAccess returns who may create a project. The default is that only an administrator or a manager may.
func (s *Service) ReadAccess(ctx context.Context, actor Actor) (AccessSettings, error) {
	var stored accessStored
	saved, err := s.readAdmin(ctx, actor, SettingAccess, &stored)
	if err != nil || !saved {
		return AccessSettings{}, err
	}
	return AccessSettings{AllowEveryone: stored.AllowEveryone, Saved: true}, nil
}

// SaveAccess stores the create-project switch.
func (s *Service) SaveAccess(ctx context.Context, actor Actor, in AccessInput) error {
	flag := in.AllowEveryone
	return s.writeSetting(ctx, actor, SettingAccess, accessStored{AllowEveryone: flag}, map[string]any{
		"group": SettingAccess, "allowEveryone": flag,
	})
}

// ReadGates returns the default criteria. An unsaved group returns the built-in text and Saved false.
func (s *Service) ReadGates(ctx context.Context, actor Actor) (GateSettings, error) {
	var stored map[string][]string
	saved, err := s.readAdmin(ctx, actor, SettingGates, &stored)
	if err != nil {
		return GateSettings{}, err
	}
	var source map[string][]string
	if saved {
		source = stored
	}
	return GateSettings{Phases: phasesOf(domain.ProjectCriteria(source)), Saved: saved}, nil
}

// SaveGates stores the criteria that later projects copy. Projects that already exist keep their own copy.
func (s *Service) SaveGates(ctx context.Context, actor Actor, phases []GatePhase) error {
	stored := map[string][]string{}
	for _, phase := range phases {
		items := make([]string, 0, len(phase.Criteria))
		for _, item := range phase.Criteria {
			item = trim(item)
			if item != "" {
				items = append(items, item)
			}
		}
		stored[trim(phase.Phase)] = items
	}
	if loc, msg := domain.InvalidGates(stored); loc != "" {
		return invalid(loc, msg)
	}
	return s.writeSetting(ctx, actor, SettingGates, stored, map[string]any{"group": SettingGates, "phases": stored})
}

// ReadSignup returns the registration switch. ForcedByEnv is true when the process was started with ALLOW_SIGNUP=true.
func (s *Service) ReadSignup(ctx context.Context, actor Actor) (SignupSettings, error) {
	stored, saved, err := s.readSignup(ctx, actor)
	if err != nil {
		return SignupSettings{}, err
	}
	return SignupSettings{
		AllowSignup: domain.SignupOpen(s.signupFromEnv.Load(), stored.AllowSignup), EmailDomains: nonNil(stored.EmailDomains),
		ForcedByEnv: s.signupFromEnv.Load(), Saved: saved,
	}, nil
}

// SaveSignup stores the registration switch. Turning it off is refused while ALLOW_SIGNUP=true. Domains can still change.
func (s *Service) SaveSignup(ctx context.Context, actor Actor, in SignupInput) error {
	if s.signupFromEnv.Load() && !in.AllowSignup {
		return &domain.Violation{Code: domain.CodeStatusNotAllowed, Message: "sign-up is opened by the environment variable"}
	}
	domains, problem := domain.NormalizeDomains(in.EmailDomains)
	if problem != "" {
		return invalid("body.emailDomains", problem)
	}
	flag := in.AllowSignup || s.signupFromEnv.Load()
	return s.writeSetting(ctx, actor, SettingSignup, signupStored{AllowSignup: flag, EmailDomains: domains}, map[string]any{
		"group": SettingSignup, "allowSignup": flag, "emailDomains": domains,
	})
}

// AuthOptions tells the login page whether to show registration and single sign-on.
func (s *Service) AuthOptions(ctx context.Context) (AuthOptions, error) {
	var out AuthOptions
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		signup, _, err := loadSignup(ctx, q)
		if err != nil {
			return err
		}
		out.SignupEmailRequired = len(signup.EmailDomains) > 0
		out.AllowSignup = domain.SignupOpen(s.signupFromEnv.Load(), signup.AllowSignup)
		oidc, _, err := loadOIDC(ctx, q)
		if err != nil {
			return err
		}
		out.OIDCEnabled = s.oidcLoginEnabled(oidc)
		out.OIDCButtonText = oidc.ButtonText
		var general generalStored
		if _, err := readSetting(ctx, q, SettingGeneral, &general); err != nil {
			return err
		}
		out.SystemName = strings.TrimSpace(general.SystemName)
		return nil
	})
	return out, err
}

func (s *Service) readSignup(ctx context.Context, actor Actor) (signupStored, bool, error) {
	var stored signupStored
	saved, err := s.readAdmin(ctx, actor, SettingSignup, &stored)
	stored.EmailDomains = nonNil(stored.EmailDomains)
	return stored, saved, err
}

func (s *Service) readAdmin(ctx context.Context, actor Actor, group string, dest any) (bool, error) {
	var saved bool
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		if _, err := s.requireAdmin(ctx, q, actor); err != nil {
			return err
		}
		ok, err := readSetting(ctx, q, group, dest)
		saved = ok
		return err
	})
	return saved, err
}

func (s *Service) writeSetting(ctx context.Context, actor Actor, group string, value any, detail map[string]any) error {
	return s.tx(ctx, nil, func(q *storedb.Queries) error {
		if _, err := s.requireAdmin(ctx, q, actor); err != nil {
			return err
		}
		return s.storeSetting(ctx, q, actor, group, value, detail)
	})
}

func (s *Service) storeSetting(ctx context.Context, q *storedb.Queries, actor Actor, group string, value any, detail map[string]any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if detail == nil {
		detail = map[string]any{}
	}
	detail["group"] = group
	if err := q.UpsertSetting(ctx, storedb.UpsertSettingParams{Key: "group:" + group, Value: raw}); err != nil {
		return err
	}
	return s.record(ctx, q, actor, ActivityInput{
		Action: "setting.updated", ObjectType: "setting", Label: group, Detail: detail,
	})
}

func readSetting(ctx context.Context, q *storedb.Queries, group string, dest any) (bool, error) {
	row, err := q.GetSetting(ctx, "group:"+group)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if len(strings.TrimSpace(row.Value)) == 0 {
		return false, nil
	}
	if err := json.Unmarshal([]byte(row.Value), dest); err != nil {
		return false, err
	}
	return true, nil
}

func loadSignup(ctx context.Context, q *storedb.Queries) (signupStored, bool, error) {
	var stored signupStored
	ok, err := readSetting(ctx, q, SettingSignup, &stored)
	return stored, ok, err
}

func phasesOf(criteria map[string][]string) []GatePhase {
	out := make([]GatePhase, 0, len(domain.AllPhases()))
	for _, phase := range domain.AllPhases() {
		out = append(out, GatePhase{Phase: string(phase), Criteria: nonNil(criteria[string(phase)])})
	}
	return out
}

func nonNil(items []string) []string {
	if items == nil {
		return []string{}
	}
	return items
}

func knownGroup(group string) bool {
	switch group {
	case SettingGeneral, SettingAccess, SettingGates, SettingMail, SettingOIDC, SettingSignup:
		return true
	default:
		return false
	}
}

func sensitiveKey(key string) bool {
	switch strings.ToLower(key) {
	case "password", "secret", "clientsecret", "token":
		return true
	default:
		return false
	}
}

func sealSecrets(box *secret.Box, value map[string]any) (map[string]any, error) {
	out := map[string]any{}
	for key, item := range value {
		text, ok := item.(string)
		if ok && sensitiveKey(key) && text != "" && !strings.HasPrefix(text, "enc:v1:") {
			if box == nil {
				return nil, invalid("body."+key, "APP_SECRET is not configured")
			}
			sealed, err := box.Encrypt(text)
			if err != nil {
				return nil, err
			}
			out[key] = sealed
			continue
		}
		out[key] = item
	}
	return out, nil
}

type generalStored struct {
	SystemName  string `json:"systemName"`
	CompanyName string `json:"companyName"`
}

// SystemName is the product name on a page that has no session, such as an expired preview.
// An empty string means that page keeps its own default.
func (s *Service) SystemName(ctx context.Context) (string, error) {
	var name string
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		var stored generalStored
		if _, err := readSetting(ctx, q, SettingGeneral, &stored); err != nil {
			return err
		}
		name = strings.TrimSpace(stored.SystemName)
		return nil
	})
	return name, err
}

func readCompanyName(ctx context.Context, q *storedb.Queries) (string, error) {
	var stored generalStored
	if _, err := readSetting(ctx, q, SettingGeneral, &stored); err != nil {
		return "", err
	}
	return strings.TrimSpace(stored.CompanyName), nil
}

func (s *Service) savedCompanyName(ctx context.Context) (string, error) {
	var name string
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		var err error
		name, err = readCompanyName(ctx, q)
		return err
	})
	return name, err
}

type accessStored struct {
	AllowEveryone bool `json:"allowEveryone"`
}

type signupStored struct {
	AllowSignup  bool     `json:"allowSignup"`
	EmailDomains []string `json:"emailDomains"`
}

func readGateMap(ctx context.Context, q *storedb.Queries) map[string][]string {
	var stored map[string][]string
	ok, err := readSetting(ctx, q, SettingGates, &stored)
	if err != nil || !ok {
		return nil
	}
	return stored
}
