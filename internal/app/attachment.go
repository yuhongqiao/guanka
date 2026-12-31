package app

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/files"
	"guanka/internal/store/storedb"
)

// ListAttachments returns the files hung on one object, newest last.
func (s *Service) ListAttachments(ctx context.Context, actor Actor, project, objectType string, objectID uuid.UUID) (Page[Attachment], error) {
	objectType, err := cleanObjectType(objectType)
	if err != nil {
		return Page[Attachment]{}, err
	}
	var out Page[Attachment]
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		if err := ensureObject(ctx, q, m.Project.ID, objectType, objectID); err != nil {
			return err
		}
		rows, err := q.ListAttachments(ctx, storedb.ListAttachmentsParams{
			ProjectID: m.Project.ID, ObjectType: objectType, ObjectID: objectID,
		})
		if err != nil {
			return err
		}
		out.Items = make([]Attachment, 0, len(rows))
		for _, row := range rows {
			out.Items = append(out.Items, Attachment{
				ID: row.ID, ObjectType: row.ObjectType, ObjectID: row.ObjectID,
				Filename: row.Filename, ContentType: row.ContentType, SizeBytes: row.SizeBytes,
				UploaderName: row.UploaderName, CreatedAt: row.CreatedAt.UTC().Format(time.RFC3339),
			})
		}
		out.Total = len(out.Items)
		return nil
	})
	return out, err
}

// UploadAttachment stores one file and hangs it on an object in the project.
// Guests cannot upload. An AI upload is recorded under the human who owns the token.
func (s *Service) UploadAttachment(ctx context.Context, actor Actor, project, objectType string, objectID uuid.UUID, filename, media string, r io.Reader) (Attachment, error) {
	objectType, err := cleanObjectType(objectType)
	if err != nil {
		return Attachment{}, err
	}
	filename, err = cleanFilename(filename)
	if err != nil {
		return Attachment{}, err
	}
	if s.files.Dir == "" || s.files.MaxBytes < 1 {
		return Attachment{}, errors.New("file store is not configured")
	}
	uploader, err := uploaderID(actor)
	if err != nil {
		return Attachment{}, err
	}
	data, err := io.ReadAll(io.LimitReader(r, s.files.MaxBytes+1))
	if err != nil {
		return Attachment{}, err
	}
	if int64(len(data)) > s.files.MaxBytes {
		return Attachment{}, ErrTooLarge
	}
	media = sniffMedia(media, data)
	var out Attachment
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionComment, false); err != nil {
			return err
		}
		if objectType == "requirement" {
			_, err := q.LockActiveRequirementAttachmentTarget(ctx, storedb.LockActiveRequirementAttachmentTargetParams{ID: objectID, ProjectID: m.Project.ID})
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
		} else if err := ensureObject(ctx, q, m.Project.ID, objectType, objectID); err != nil {
			return err
		}
		sum, n, err := s.files.Save(bytes.NewReader(data))
		if errors.Is(err, files.ErrTooLarge) {
			return ErrTooLarge
		}
		if err != nil {
			return err
		}
		raw, err := hex.DecodeString(sum)
		if err != nil || len(raw) != 32 {
			return errors.New("stored file has a bad hash")
		}
		row, err := q.InsertAttachment(ctx, storedb.InsertAttachmentParams{
			ProjectID: m.Project.ID, ObjectType: objectType, ObjectID: objectID,
			Filename: filename, ContentType: media, SizeBytes: n, Sha256: raw, UploaderID: uploader,
		})
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "attachment.uploaded", ObjectType: "attachment",
			ObjectID: &row.ID, Label: filename,
			Detail: map[string]any{"objectType": objectType},
		}); err != nil {
			return err
		}
		name, err := userName(ctx, q, uploader)
		if err != nil {
			return err
		}
		out = attachmentOf(row, name)
		return nil
	})
	return out, err
}

// FileRange selects bytes from a download. The zero value reads the whole file.
type FileRange struct {
	Offset int64
	Limit  int64
}

func (r FileRange) Read(src io.ReaderAt, size int64) ([]byte, error) {
	if r.Offset < 0 || r.Offset > size {
		return nil, invalid("offset", "offset must be within the file")
	}
	n := size - r.Offset
	if r.Limit > 0 {
		n = min(n, r.Limit)
	}
	data := make([]byte, n)
	if n == 0 {
		return data, nil
	}
	_, err := src.ReadAt(data, r.Offset)
	return data, err
}

// OpenAttachment reads a file the caller is allowed to see.
func (s *Service) OpenAttachment(ctx context.Context, actor Actor, project string, id uuid.UUID) (Attachment, []byte, error) {
	return s.OpenAttachmentRange(ctx, actor, project, id, false, FileRange{})
}

func (s *Service) OpenThumbnail(ctx context.Context, actor Actor, project string, id uuid.UUID) (Attachment, []byte, error) {
	return s.OpenAttachmentRange(ctx, actor, project, id, true, FileRange{})
}

// OpenAttachmentRange applies the range to the thumbnail if requested.
func (s *Service) OpenAttachmentRange(ctx context.Context, actor Actor, project string, id uuid.UUID, thumbnail bool, part FileRange) (Attachment, []byte, error) {
	var meta Attachment
	var sum string
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		row, err := q.GetAttachment(ctx, storedb.GetAttachmentParams{ID: id, ProjectID: m.Project.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		name, err := userName(ctx, q, row.UploaderID)
		if err != nil {
			return err
		}
		meta = attachmentOf(row, name)
		sum = hex.EncodeToString(row.Sha256)
		return nil
	})
	if err != nil {
		return Attachment{}, nil, err
	}
	file, err := s.files.Open(sum)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Attachment{}, nil, ErrNotFound
		}
		return Attachment{}, nil, err
	}
	defer file.Close()
	if thumbnail {
		switch meta.ContentType {
		case "image/png", "image/jpeg", "image/gif":
			data, err := files.Thumbnail(ctx, file)
			if err != nil {
				return Attachment{}, nil, ErrNotFound
			}
			meta.ContentType = "image/jpeg"
			meta.SizeBytes = int64(len(data))
			if part != (FileRange{}) {
				data, err = part.Read(bytes.NewReader(data), meta.SizeBytes)
			}
			return meta, data, err
		case "image/webp", "image/avif":
			// These are decoded by the browser, not the Go standard library.
		default:
			return Attachment{}, nil, ErrNotFound
		}
	}
	data, err := part.Read(file, meta.SizeBytes)
	if err != nil {
		return Attachment{}, nil, err
	}
	return meta, data, nil
}

// DeleteAttachment marks a file deleted. The bytes stay on disk.
func (s *Service) DeleteAttachment(ctx context.Context, actor Actor, project string, id uuid.UUID) error {
	return s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enterWrite(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionComment, false); err != nil {
			return err
		}
		if m.Agent {
			if v := domain.AllowDelegation(m.Role, m.AgentGrants.DeleteAttachments); v != nil {
				return v
			}
		}
		row, err := q.MarkAttachmentDeleted(ctx, storedb.MarkAttachmentDeletedParams{ID: id, ProjectID: m.Project.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "attachment.deleted", ObjectType: "attachment",
			ObjectID: &row.ID, Label: row.Filename, Detail: map[string]any{"objectType": row.ObjectType},
		})
	})
}

func ensureObject(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, objectType string, id uuid.UUID) error {
	var err error
	switch objectType {
	case "requirement":
		_, err = q.RequirementIDInProject(ctx, storedb.RequirementIDInProjectParams{ID: id, ProjectID: projectID})
	case "task":
		_, err = q.GetTaskInProject(ctx, storedb.GetTaskInProjectParams{ID: id, ProjectID: projectID})
	case "bug":
		_, err = q.BugIDInProject(ctx, storedb.BugIDInProjectParams{ID: id, ProjectID: projectID})
	case "test_case":
		_, err = q.TestCaseIDInProject(ctx, storedb.TestCaseIDInProjectParams{ID: id, ProjectID: projectID})
	case "comment":
		_, err = q.CommentIDInProject(ctx, storedb.CommentIDInProjectParams{ID: id, ProjectID: projectID})
	case "doc":
		_, err = q.GetDoc(ctx, storedb.GetDocParams{ID: id, ProjectID: projectID})
	case "dependency":
		_, err = q.DependencyIDInProject(ctx, storedb.DependencyIDInProjectParams{ID: id, ProjectID: projectID})
	case "review":
		_, err = q.GetReviewInProject(ctx, storedb.GetReviewInProjectParams{ID: id, ProjectID: projectID})
	default:
		return invalid("body.objectType", "unknown object type")
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func attachmentOf(row storedb.Attachment, name string) Attachment {
	return Attachment{
		ID: row.ID, ObjectType: row.ObjectType, ObjectID: row.ObjectID,
		Filename: row.Filename, ContentType: row.ContentType, SizeBytes: row.SizeBytes,
		UploaderName: name, CreatedAt: row.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func userName(ctx context.Context, q *storedb.Queries, id uuid.UUID) (string, error) {
	user, err := q.GetUser(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return user.Name, nil
}

func uploaderID(actor Actor) (uuid.UUID, error) {
	switch actor.Kind {
	case KindHuman:
		if actor.UserID == uuid.Nil {
			return uuid.UUID{}, ErrNotFound
		}
		return actor.UserID, nil
	case KindAgent:
		if actor.OwnerID == uuid.Nil {
			return uuid.UUID{}, errors.New("agent has no owner")
		}
		return actor.OwnerID, nil
	default:
		return uuid.UUID{}, ErrNotFound
	}
}

func cleanObjectType(value string) (string, error) {
	switch strings.TrimSpace(value) {
	case "requirement", "task", "bug", "test_case", "comment", "doc", "dependency", "review":
		return strings.TrimSpace(value), nil
	default:
		return "", invalid("body.objectType", "unknown object type")
	}
}

func cleanFilename(value string) (string, error) {
	value = filepath.Base(strings.ReplaceAll(strings.TrimSpace(value), "\\", "/"))
	if value == "" || value == "." || value == ".." || utf8.RuneCountInString(value) > 200 {
		return "", invalid("body.file", "choose a file name")
	}
	return value, nil
}

func sniffMedia(header string, data []byte) string {
	parsed, _, err := mime.ParseMediaType(header)
	if err == nil && parsed != "" && parsed != "application/octet-stream" {
		return parsed
	}
	detected := http.DetectContentType(data)
	if strings.HasPrefix(detected, "image/") {
		return detected
	}
	if err == nil && parsed != "" {
		return parsed
	}
	return "application/octet-stream"
}
