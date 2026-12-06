// Package oidc talks to an OpenID Connect provider.
// The authorization-code flow uses state, nonce and PKCE. The callback address
// is chosen by the caller and is not taken from the browser.
package oidc

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"time"

	goidc "github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// ErrState means the callback state does not match the login that was started.
var ErrState = errors.New("oidc state does not match")

// ErrNonce means the identity token was not minted for this login.
var ErrNonce = errors.New("oidc nonce does not match")

// ErrToken means the provider or the identity token was rejected.
var ErrToken = errors.New("oidc token was rejected")

// Config is one provider. RedirectURL is the fixed callback under PUBLIC_URL.
type Config struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	RedirectURL  string
}

// Pending is the login that was just started. The caller stores it in an encrypted cookie.
type Pending struct {
	State    string
	Nonce    string
	Verifier string
}

// Identity is the person the provider authenticated.
type Identity struct {
	Email   string
	Name    string
	Subject string
}

// Begin asks the provider for an authorization address.
func Begin(ctx context.Context, cfg Config) (string, Pending, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	provider, err := provider(ctx, cfg.Issuer)
	if err != nil {
		return "", Pending{}, err
	}
	verifier := oauth2.GenerateVerifier()
	state, err := randomToken()
	if err != nil {
		return "", Pending{}, err
	}
	nonce, err := randomToken()
	if err != nil {
		return "", Pending{}, err
	}
	authURL := oauthConfig(cfg, provider).AuthCodeURL(state, goidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier))
	return authURL, Pending{State: state, Nonce: nonce, Verifier: verifier}, nil
}

// Finish exchanges the code and checks the issuer, the state and the nonce.
func Finish(ctx context.Context, cfg Config, pending Pending, code, state string) (Identity, error) {
	if subtle.ConstantTimeCompare([]byte(state), []byte(pending.State)) != 1 || pending.State == "" {
		return Identity{}, ErrState
	}
	if code == "" || pending.Verifier == "" {
		return Identity{}, ErrToken
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	provider, err := provider(ctx, cfg.Issuer)
	if err != nil {
		return Identity{}, err
	}
	token, err := oauthConfig(cfg, provider).Exchange(ctx, code, oauth2.VerifierOption(pending.Verifier))
	if err != nil {
		return Identity{}, ErrToken
	}
	raw, _ := token.Extra("id_token").(string)
	if raw == "" {
		return Identity{}, ErrToken
	}
	checked := provider.Verifier(&goidc.Config{ClientID: cfg.ClientID})
	idToken, err := checked.Verify(ctx, raw)
	if err != nil {
		return Identity{}, ErrToken
	}
	if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(pending.Nonce)) != 1 {
		return Identity{}, ErrNonce
	}
	var claims struct {
		Email         string `json:"email"`
		EmailVerified *bool  `json:"email_verified"`
		Name          string `json:"name"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return Identity{}, ErrToken
	}
	if claims.EmailVerified != nil && !*claims.EmailVerified {
		return Identity{}, ErrToken
	}
	email := strings.ToLower(strings.TrimSpace(claims.Email))
	if !strings.Contains(email, "@") {
		return Identity{}, ErrToken
	}
	return Identity{Email: email, Name: strings.TrimSpace(claims.Name), Subject: idToken.Subject}, nil
}

func provider(ctx context.Context, issuer string) (*goidc.Provider, error) {
	ctx = goidc.ClientContext(ctx, &http.Client{Timeout: 10 * time.Second})
	found, err := goidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, ErrToken
	}
	return found, nil
}

func oauthConfig(cfg Config, provider *goidc.Provider) *oauth2.Config {
	return &oauth2.Config{
		ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret,
		Endpoint: provider.Endpoint(), RedirectURL: cfg.RedirectURL,
		Scopes: []string{goidc.ScopeOpenID, "email", "profile"},
	}
}

func randomToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
