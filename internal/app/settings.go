package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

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
)

// SetBox installs the cipher used for sensitive setting fields.
func (s *Service) SetBox(box *secret.Box) { s.box = box }

// GetSettings returns one group. Sensitive strings are decrypted.
// Only a system administrator can call it.
func (s *Service) GetSettings(ctx context.Context, actor Actor, group string) (map[string]any, error) {
	if !knownGroup(group) {
		return nil, invalid("path.group", "unknown settings group")
	}
	var out map[string]any
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		if _, err := s.requireAdmin(ctx, q, actor); err != nil {
			return err
		}
		row, err := q.GetSetting(ctx, "group:"+group)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				out = map[string]any{}
				return nil
			}
			return err
		}
		if err := json.Unmarshal([]byte(row.Value), &out); err != nil {
			return err
		}
		return openSecrets(s.box, out)
	})
	return out, err
}

// PutSettings replaces one group. Sensitive strings are encrypted before they are stored.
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
	raw, err := json.Marshal(sealed)
	if err != nil {
		return err
	}
	return s.tx(ctx, nil, func(q *storedb.Queries) error {
		if _, err := s.requireAdmin(ctx, q, actor); err != nil {
			return err
		}
		if err := q.UpsertSetting(ctx, storedb.UpsertSettingParams{Key: "group:" + group, Value: raw}); err != nil {
			return err
		}
		return s.record(ctx, q, actor, ActivityInput{
			Action: "setting.updated", ObjectType: "setting", Label: group,
			Detail: map[string]any{"group": group},
		})
	})
}

func knownGroup(group string) bool {
	switch group {
	case SettingGeneral, SettingAccess, SettingGates, SettingMail, SettingOIDC:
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

func openSecrets(box *secret.Box, value map[string]any) error {
	for key, item := range value {
		text, ok := item.(string)
		if !ok || !sensitiveKey(key) || !strings.HasPrefix(text, "enc:v1:") {
			continue
		}
		if box == nil {
			return invalid("body."+key, "APP_SECRET is not configured")
		}
		plain, err := box.Decrypt(text)
		if err != nil {
			return err
		}
		value[key] = plain
	}
	return nil
}
