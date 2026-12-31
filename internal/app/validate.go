package app

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"guanka/internal/domain"
)

var (
	projectCodePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,31}$`)
	versionCodePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,31}$`)
)

func trim(s string) string { return strings.TrimSpace(s) }

func validEmail(email string) bool {
	if strings.ContainsAny(email, " \t") || strings.Count(email, "@") != 1 {
		return false
	}
	addr, err := mail.ParseAddress(email)
	return err == nil && addr.Address == email && strings.Contains(email, ".")
}

var accountKeys = map[string]string{"user_email_key": "body.email", "user_username_key": "body.username"}

func accountLabel(username, email string) string {
	if username != "" {
		return username
	}
	return email
}

func validateIdentity(username, email string) error {
	if username == "" && email == "" {
		return invalid("body.username", "enter a username or email address")
	}
	if username != "" && !domain.ValidUsername(username) {
		return invalid("body.username", "invalid username")
	}
	if email != "" && (len(email) > 320 || !validEmail(email)) {
		return invalid("body.email", "enter an email address")
	}
	return nil
}

func validPassword(password string) bool { return utf8.RuneCountInString(password) >= 8 }

// readablePassword is a password a person can type from a log line.
func readablePassword() (string, error) {
	const alphabet = "abcdefghijkmnpqrstuvwxyz23456789"
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	tail := make([]byte, len(buf))
	for i, value := range buf {
		tail[i] = alphabet[int(value)%len(alphabet)]
	}
	return "correct-horse-" + string(tail), nil
}

func (s *Service) parseDate(value string) (time.Time, error) {
	parsed, err := time.ParseInLocation("2006-01-02", value, s.Now().Location())
	if err != nil {
		return time.Time{}, err
	}
	return parsed, nil
}

// activitySpan turns optional YYYY-MM-DD values into an inclusive start and an
// exclusive end (the next midnight). empty is true when from is after to.
func (s *Service) activitySpan(from, to string) (start, end *time.Time, empty bool, err error) {
	from = trim(from)
	to = trim(to)
	if from != "" {
		day, parseErr := s.parseDate(from)
		if parseErr != nil {
			return nil, nil, false, invalid("query.from", "from must be YYYY-MM-DD")
		}
		start = &day
	}
	if to != "" {
		day, parseErr := s.parseDate(to)
		if parseErr != nil {
			return nil, nil, false, invalid("query.to", "to must be YYYY-MM-DD")
		}
		next := day.AddDate(0, 0, 1)
		end = &next
	}
	if start != nil && end != nil && !start.Before(*end) {
		empty = true
	}
	return start, end, empty, nil
}

func (s *Service) beforeToday(day time.Time) bool {
	y, m, d := day.In(s.Now().Location()).Date()
	got := time.Date(y, m, d, 0, 0, 0, 0, s.Now().Location())
	return got.Before(s.Today())
}

func formatDate(day *time.Time) string {
	if day == nil || day.IsZero() {
		return ""
	}
	return day.Format("2006-01-02")
}

// dayText is a calendar day in the service timezone. Timestamps from the database
// are converted first, so a stored instant does not shift onto the next day.
func (s *Service) dayText(day *time.Time) string {
	if day == nil || day.IsZero() {
		return ""
	}
	return day.In(s.Now().Location()).Format("2006-01-02")
}

// passedDay is the day a passed phase shows on the board and the delivery list.
// A recorded pass date wins. Otherwise the day the status last changed is used.
func (s *Service) passedDay(status string, passedAt *time.Time, updated time.Time) string {
	if status != string(domain.StatusPassed) {
		return ""
	}
	if passedAt != nil && !passedAt.IsZero() {
		return s.dayText(passedAt)
	}
	return s.dayText(&updated)
}

func page(limit, offset int) (int32, int32, error) {
	if limit == 0 {
		limit = 50
	}
	if limit < 1 || limit > 200 || offset < 0 {
		return 0, 0, &ValidationError{Fields: []FieldError{{
			Location: "query.limit", Message: "limit must be from 1 to 200 and offset must be at least 0",
		}}}
	}
	return int32(limit), int32(offset), nil
}

func requirementCode(n int32) string { return fmt.Sprintf("REQ-%03d", n) }

func taskCode(n int32) string { return fmt.Sprintf("T%d", n) }

func suggestedDocPath(code, name string) string {
	name = strings.NewReplacer("/", "-", "\\", "-").Replace(trim(name))
	return "docs/1_需求/" + code + "-" + name + ".md"
}

func newSecret() (string, []byte, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, err
	}
	token := base64.RawURLEncoding.EncodeToString(buf)
	sum := sha256.Sum256([]byte(token))
	return token, sum[:], nil
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func actorCols(actor Actor) (kind *string, userID, agentID *uuid.UUID) {
	switch actor.Kind {
	case KindHuman:
		k := string(KindHuman)
		id := actor.UserID
		return &k, &id, nil
	case KindAgent:
		k := string(KindAgent)
		id := actor.AgentID
		return &k, nil, &id
	default:
		return nil, nil, nil
	}
}

func forbid(message string) *domain.Violation {
	return &domain.Violation{Code: domain.CodeForbidden, Message: message}
}

func statusNot(message string) *domain.Violation {
	return &domain.Violation{Code: domain.CodeStatusNotAllowed, Message: message}
}

func invalid(location, message string) *ValidationError {
	return &ValidationError{Fields: []FieldError{{Location: location, Message: message}}}
}
