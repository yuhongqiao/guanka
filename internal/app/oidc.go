package app

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	oidcflow "guanka/internal/oidc"
	"guanka/internal/store/storedb"
)

type oidcStored struct {
	Enabled      bool     `json:"enabled"`
	Issuer       string   `json:"issuer"`
	ClientID     string   `json:"clientId"`
	ClientSecret string   `json:"clientSecret,omitempty"`
	ButtonText   string   `json:"buttonText"`
	EmailDomains []string `json:"emailDomains"`
	AutoCreate   bool     `json:"autoCreate"`
}

func (o oidcStored) ready() bool {
	return o.Enabled && strings.TrimSpace(o.Issuer) != "" && strings.TrimSpace(o.ClientID) != "" && o.ClientSecret != ""
}

type oidcPending struct {
	State    string `json:"s"`
	Nonce    string `json:"n"`
	Verifier string `json:"v"`
	Exp      int64  `json:"e"`
}

// ReadOIDC returns the single sign-on client. The secret itself is never returned.
func (s *Service) ReadOIDC(ctx context.Context, actor Actor) (OIDCSettings, error) {
	stored, saved, err := s.loadOIDC(ctx, actor)
	if err != nil {
		return OIDCSettings{}, err
	}
	return oidcView(s, stored, saved), nil
}

// SaveOIDC stores the single sign-on client. An empty secret leaves the stored one in place.
func (s *Service) SaveOIDC(ctx context.Context, actor Actor, in OIDCInput) error {
	in.Issuer = trim(in.Issuer)
	in.ClientID = trim(in.ClientID)
	in.ButtonText = trim(in.ButtonText)
	if loc, msg := domain.InvalidIssuer(in.Issuer, in.Enabled); loc != "" {
		return invalid(loc, msg)
	}
	if in.Enabled && in.ClientID == "" {
		return invalid("body.clientId", "enter the client id")
	}
	if loc, msg := domain.InvalidName("body.clientId", in.ClientID, 200); loc != "" {
		return invalid(loc, msg)
	}
	if loc, msg := domain.InvalidName("body.buttonText", in.ButtonText, 40); loc != "" {
		return invalid(loc, msg)
	}
	domains, problem := domain.NormalizeDomains(in.EmailDomains)
	if problem != "" {
		return invalid("body.emailDomains", problem)
	}
	var changed bool
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		if _, err := s.requireAdmin(ctx, q, actor); err != nil {
			return err
		}
		prev, _, err := loadOIDC(ctx, q)
		if err != nil {
			return err
		}
		secret := prev.ClientSecret
		if in.ClientSecret != "" {
			sealed, err := s.sealSecret(in.ClientSecret, "body.clientSecret")
			if err != nil {
				return err
			}
			secret = sealed
			changed = true
		}
		next := oidcStored{
			Enabled: in.Enabled, Issuer: in.Issuer, ClientID: in.ClientID, ClientSecret: secret,
			ButtonText: in.ButtonText, EmailDomains: domains, AutoCreate: in.AutoCreate,
		}
		return s.storeSetting(ctx, q, actor, SettingOIDC, next, map[string]any{
			"enabled": next.Enabled, "issuer": next.Issuer, "clientId": next.ClientID,
			"buttonText": next.ButtonText, "emailDomains": domains, "autoCreate": next.AutoCreate,
			"clientSecretChanged": changed,
		})
	})
	return err
}

// BeginOIDC starts the authorization-code flow. The cookie is the encrypted pending login.
// The returned address is the provider. The callback address is always under PUBLIC_URL.
func (s *Service) BeginOIDC(ctx context.Context) (string, string, error) {
	cfg, stored, err := s.oidcClient(ctx)
	if err != nil {
		return "", "", err
	}
	if !stored.ready() {
		return "", "", &domain.Violation{Code: domain.CodeOIDCNotConfigured, Message: "single sign-on is not configured"}
	}
	authURL, pending, err := oidcflow.Begin(ctx, cfg)
	if err != nil {
		return "", "", &domain.Violation{Code: domain.CodeOIDCTokenInvalid, Message: "company sign-in did not finish"}
	}
	sealed, err := s.sealPending(oidcPending{State: pending.State, Nonce: pending.Nonce, Verifier: pending.Verifier, Exp: s.Now().Add(10 * time.Minute).Unix()})
	if err != nil {
		return "", "", err
	}
	return authURL, sealed, nil
}

// FinishOIDC checks the callback and opens a session. ip is the address used for the login rate limit.
func (s *Service) FinishOIDC(ctx context.Context, sealed, code, state, ip string) (LoginResult, error) {
	if !s.loginLimit.allow(loginLimitKey(ip)) {
		return LoginResult{}, ErrRateLimited
	}
	pending, err := s.openPending(sealed)
	if err != nil || pending.Exp < s.Now().Unix() {
		return LoginResult{}, &domain.Violation{Code: domain.CodeOIDCStateInvalid, Message: "the sign-in session expired"}
	}
	cfg, stored, err := s.oidcClient(ctx)
	if err != nil {
		return LoginResult{}, err
	}
	if !stored.ready() {
		return LoginResult{}, &domain.Violation{Code: domain.CodeOIDCNotConfigured, Message: "single sign-on is not configured"}
	}
	identity, err := oidcflow.Finish(ctx, cfg, oidcflow.Pending{State: pending.State, Nonce: pending.Nonce, Verifier: pending.Verifier}, code, state)
	if errors.Is(err, oidcflow.ErrState) {
		return LoginResult{}, &domain.Violation{Code: domain.CodeOIDCStateInvalid, Message: "the sign-in session expired"}
	}
	if errors.Is(err, oidcflow.ErrNonce) {
		return LoginResult{}, &domain.Violation{Code: domain.CodeOIDCNonceInvalid, Message: "the identity token was not issued for this sign-in"}
	}
	if err != nil {
		return LoginResult{}, &domain.Violation{Code: domain.CodeOIDCTokenInvalid, Message: "company sign-in did not finish"}
	}
	var result LoginResult
	err = s.tx(ctx, map[string]string{"user_email_key": "body.email"}, func(q *storedb.Queries) error {
		row, err := q.GetUserByEmail(ctx, identity.Email)
		exists := err == nil
		if errors.Is(err, pgx.ErrNoRows) {
			err = nil
		}
		if err != nil {
			return err
		}
		if v := domain.DecideOIDC(identity.Email, stored.EmailDomains, exists, exists && row.Status == "active", stored.AutoCreate); v != nil {
			return v
		}
		if !exists {
			id, err := s.insertOIDCUser(ctx, q, identity)
			if err != nil {
				return err
			}
			row, err = q.GetUser(ctx, id)
			if err != nil {
				return err
			}
		} else if row.MustChangePassword {
			if err := s.voidInitialPassword(ctx, q, row); err != nil {
				return err
			}
			row.MustChangePassword = false
		}
		opened, err := s.openSession(ctx, q, row)
		if err != nil {
			return err
		}
		result = opened
		return nil
	})
	return result, err
}

func (s *Service) insertOIDCUser(ctx context.Context, q *storedb.Queries, identity oidcflow.Identity) (uuid.UUID, error) {
	name := trim(identity.Name)
	if name == "" {
		name, _, _ = strings.Cut(identity.Email, "@")
	}
	if utf8.RuneCountInString(name) > 80 {
		name = string([]rune(name)[:80])
	}
	hash, err := randomPasswordHash()
	if err != nil {
		return uuid.Nil, err
	}
	created, err := q.InsertOrgUser(ctx, storedb.InsertOrgUserParams{
		Email: identity.Email, Name: name, PasswordHash: hash,
		GlobalRole: string(domain.GlobalUser), MustChangePassword: false,
	})
	if err != nil {
		return uuid.Nil, err
	}
	if err := s.record(ctx, q, System(SourceWeb), ActivityInput{
		Action: "user.created", ObjectType: "user", ObjectID: &created, Label: identity.Email,
	}); err != nil {
		return uuid.Nil, err
	}
	return created, nil
}

func (s *Service) oidcClient(ctx context.Context) (oidcflow.Config, oidcStored, error) {
	var stored oidcStored
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		loaded, _, err := loadOIDC(ctx, q)
		stored = loaded
		return err
	})
	if err != nil {
		return oidcflow.Config{}, oidcStored{}, err
	}
	secret := ""
	if stored.ClientSecret != "" {
		secret, err = s.openSecret(stored.ClientSecret)
		if err != nil {
			return oidcflow.Config{}, oidcStored{}, &domain.Violation{Code: domain.CodeOIDCNotConfigured, Message: "single sign-on is not configured"}
		}
	}
	return oidcflow.Config{
		Issuer: stored.Issuer, ClientID: stored.ClientID, ClientSecret: secret, RedirectURL: s.oidcCallbackURL(),
	}, stored, nil
}

func (s *Service) oidcCallbackURL() string {
	if s.publicURL == "" {
		return "/api/auth/oidc/callback"
	}
	return s.publicURL + "/api/auth/oidc/callback"
}

func (s *Service) loadOIDC(ctx context.Context, actor Actor) (oidcStored, bool, error) {
	var stored oidcStored
	var saved bool
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		if _, err := s.requireAdmin(ctx, q, actor); err != nil {
			return err
		}
		ok, err := readSetting(ctx, q, SettingOIDC, &stored)
		saved = ok
		return err
	})
	return stored, saved, err
}

func loadOIDC(ctx context.Context, q *storedb.Queries) (oidcStored, bool, error) {
	var stored oidcStored
	ok, err := readSetting(ctx, q, SettingOIDC, &stored)
	stored.EmailDomains = nonNil(stored.EmailDomains)
	return stored, ok, err
}

func oidcView(s *Service, stored oidcStored, saved bool) OIDCSettings {
	return OIDCSettings{
		Enabled: stored.Enabled, Issuer: stored.Issuer, ClientID: stored.ClientID,
		ClientSecretSet: stored.ClientSecret != "", SecretUnreadable: s.secretUnreadable(stored.ClientSecret),
		ButtonText: stored.ButtonText, EmailDomains: nonNil(stored.EmailDomains), AutoCreate: stored.AutoCreate,
		CallbackURL: s.oidcCallbackURL(), Saved: saved,
	}
}

// oidcLoginEnabled is true only when the stored client can actually sign someone in.
// A secret sealed with another APP_SECRET stays in the database, but the login page hides the button.
func (s *Service) oidcLoginEnabled(stored oidcStored) bool {
	return stored.ready() && !s.secretUnreadable(stored.ClientSecret)
}

func (s *Service) secretUnreadable(sealed string) bool {
	if sealed == "" {
		return false
	}
	_, err := s.openSecret(sealed)
	return err != nil
}

// voidInitialPassword replaces an administrator's initial password and clears the change-password flag.
// The random value is only hashed; the activity records why, never the password.
func (s *Service) voidInitialPassword(ctx context.Context, q *storedb.Queries, row storedb.User) error {
	hash, err := randomPasswordHash()
	if err != nil {
		return err
	}
	if err := q.SetUserPassword(ctx, storedb.SetUserPasswordParams{
		ID: row.ID, PasswordHash: hash, MustChangePassword: false,
	}); err != nil {
		return err
	}
	return s.record(ctx, q, System(SourceWeb), ActivityInput{
		Action: "user.password_voided", ObjectType: "user", ObjectID: &row.ID, Label: row.Email,
		Detail: map[string]any{"reason": "oidc"},
	})
}

func randomPasswordHash() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return HashPassword(base64.RawURLEncoding.EncodeToString(buf))
}

func (s *Service) sealPending(pending oidcPending) (string, error) {
	raw, err := json.Marshal(pending)
	if err != nil {
		return "", err
	}
	return s.sealSecret(string(raw), "body.clientSecret")
}

func (s *Service) openPending(sealed string) (oidcPending, error) {
	plain, err := s.openSecret(sealed)
	if err != nil {
		return oidcPending{}, err
	}
	var pending oidcPending
	if err := json.Unmarshal([]byte(plain), &pending); err != nil {
		return oidcPending{}, err
	}
	return pending, nil
}
