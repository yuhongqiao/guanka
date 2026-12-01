package app

import (
	"context"
	"crypto/tls"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"guanka/internal/domain"
	"guanka/internal/secret"
	"guanka/internal/store/storedb"
)

type mailStored struct {
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Encryption string `json:"encryption"`
	Username   string `json:"username"`
	Password   string `json:"password,omitempty"`
	From       string `json:"from"`
}

// ReadMail returns the mail server. The password itself is never returned.
func (s *Service) ReadMail(ctx context.Context, actor Actor) (MailSettings, error) {
	stored, saved, err := s.loadMail(ctx, actor)
	if err != nil || !saved {
		return MailSettings{}, err
	}
	return mailView(stored, true), nil
}

// SaveMail stores the mail server. An empty password leaves the stored password in place.
func (s *Service) SaveMail(ctx context.Context, actor Actor, in MailInput) error {
	in.Host = trim(in.Host)
	in.Encryption = strings.ToLower(trim(in.Encryption))
	in.Username = trim(in.Username)
	in.From = trim(in.From)
	if loc, msg := domain.InvalidMail(in.Host, in.Port, in.Encryption, in.From); loc != "" {
		return invalid(loc, msg)
	}
	var changed bool
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		if _, err := s.requireAdmin(ctx, q, actor); err != nil {
			return err
		}
		prev, _, err := loadMail(ctx, q)
		if err != nil {
			return err
		}
		password := prev.Password
		if in.Password != "" {
			sealed, err := s.sealSecret(in.Password, "body.password")
			if err != nil {
				return err
			}
			password = sealed
			changed = true
		}
		next := mailStored{
			Host: in.Host, Port: in.Port, Encryption: in.Encryption,
			Username: in.Username, Password: password, From: in.From,
		}
		return s.storeSetting(ctx, q, actor, SettingMail, next, map[string]any{
			"host": next.Host, "port": next.Port, "encryption": next.Encryption,
			"username": next.Username, "from": next.From, "passwordChanged": changed,
		})
	})
	return err
}

// SendTestMail delivers one message to to. A failure keeps the mail server's reply.
func (s *Service) SendTestMail(ctx context.Context, actor Actor, to string) error {
	to = trim(to)
	if !validEmail(to) {
		return invalid("body.to", "enter an email address")
	}
	stored, saved, err := s.loadMail(ctx, actor)
	if err != nil {
		return err
	}
	if !saved || stored.Host == "" {
		return invalid("body.host", "set the mail server first")
	}
	password := ""
	if stored.Password != "" {
		password, err = s.openSecret(stored.Password)
		if err != nil {
			return &domain.Violation{Code: domain.CodeSMTPFailed, Message: "the stored password cannot be read"}
		}
	}
	if stored.Username != "" && password == "" {
		return invalid("body.password", "enter the password")
	}
	stored.Password = password
	if err := deliverMail(ctx, stored, to); err != nil {
		return &domain.Violation{Code: domain.CodeSMTPFailed, Message: redactSecret(err.Error(), password)}
	}
	return nil
}

func (s *Service) loadMail(ctx context.Context, actor Actor) (mailStored, bool, error) {
	var stored mailStored
	var saved bool
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		if _, err := s.requireAdmin(ctx, q, actor); err != nil {
			return err
		}
		ok, err := readSetting(ctx, q, SettingMail, &stored)
		saved = ok
		return err
	})
	return stored, saved, err
}

func loadMail(ctx context.Context, q *storedb.Queries) (mailStored, bool, error) {
	var stored mailStored
	ok, err := readSetting(ctx, q, SettingMail, &stored)
	return stored, ok, err
}

func mailView(stored mailStored, saved bool) MailSettings {
	return MailSettings{
		Host: stored.Host, Port: stored.Port, Encryption: stored.Encryption,
		Username: stored.Username, From: stored.From, PasswordSet: stored.Password != "", Saved: saved,
	}
}

func (s *Service) sealSecret(plain, location string) (string, error) {
	if s.box == nil {
		return "", invalid(location, "APP_SECRET is not configured")
	}
	sealed, err := s.box.Encrypt(plain)
	if err != nil {
		return "", err
	}
	return sealed, nil
}

func (s *Service) openSecret(sealed string) (string, error) {
	if s.box == nil {
		return "", secret.ErrCannotDecrypt
	}
	return s.box.Decrypt(sealed)
}

func redactSecret(text, secret string) string {
	if secret != "" {
		text = strings.ReplaceAll(text, secret, "[redacted]")
	}
	if strings.TrimSpace(text) == "" {
		return "the mail server refused the message"
	}
	return text
}

func deliverMail(ctx context.Context, cfg mailStored, to string) error {
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	var conn net.Conn
	var err error
	if cfg.Encryption == "tls" {
		conn, err = (&tls.Dialer{
			NetDialer: dialer,
			Config:    &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12},
		}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	client, err := smtp.NewClient(conn, cfg.Host)
	if err != nil {
		return err
	}
	defer client.Close()
	if err := client.Hello("localhost"); err != nil {
		return err
	}
	if cfg.Encryption == "starttls" {
		if err := client.StartTLS(&tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
	}
	if cfg.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host)); err != nil {
			return err
		}
	}
	if err := client.Mail(cfg.From); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	body := strings.Join([]string{
		"From: " + cfg.From,
		"To: " + to,
		"Subject: Guanka test",
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"",
		"This is a test message from Guanka.",
		"",
	}, "\r\n")
	if _, err := writer.Write([]byte(body)); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return client.Quit()
}
