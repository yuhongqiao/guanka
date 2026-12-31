package app

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"guanka/internal/domain"
	"guanka/internal/files"
	"guanka/internal/render"
	"guanka/internal/store/storedb"
)

// MasterSubmit is one new master-document version. File is set for an upload.
// A markdown body and a file together are refused.
type MasterSubmit struct {
	Kind         string
	Note         string
	Requirements []string
	Body         string
	FileName     string
	Media        string
	File         io.Reader
}

// MasterActor is the person or AI who submitted a version or took a baseline.
type MasterActor struct {
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	OwnerName string `json:"ownerName,omitempty"`
}

// MasterDocView is one stored version. HTML is set only for sanitized markdown.
type MasterDocView struct {
	Kind         string      `json:"kind"`
	Version      int         `json:"version"`
	Format       string      `json:"format"`
	Note         string      `json:"note"`
	HTML         string      `json:"html,omitempty"`
	Body         string      `json:"body,omitempty"`
	FileName     string      `json:"fileName,omitempty"`
	FileSize     int64       `json:"fileSize,omitempty"`
	Requirements []string    `json:"requirements"`
	PreviewURL   string      `json:"previewUrl,omitempty"`
	DownloadURL  string      `json:"downloadUrl,omitempty"`
	Submitter    MasterActor `json:"submitter"`
	CreatedAt    string      `json:"createdAt"`
}

// MasterKindView is one of the four documents, the version on screen, and the history.
type MasterKindView struct {
	Kind    string          `json:"kind"`
	Current *MasterDocView  `json:"current"`
	History []MasterDocView `json:"history"`
}

// MasterRef is a master document version number. Version 0 means there was none.
type MasterRef struct {
	Kind    string `json:"kind"`
	Version int    `json:"version"`
}

// BaselineView is one read-only baseline.
type BaselineView struct {
	ID      string      `json:"id"`
	Name    string      `json:"name"`
	Trigger string      `json:"trigger"`
	Version string      `json:"version"`
	At      string      `json:"at"`
	Actor   MasterActor `json:"actor"`
	Docs    []MasterRef `json:"docs"`
}

// ReqNode is one requirement in a set. Children are its supplements and changes.
type ReqNode struct {
	Code     string    `json:"code"`
	Name     string    `json:"name"`
	Phase    string    `json:"phase"`
	Status   string    `json:"status"`
	Relation string    `json:"relation,omitempty"`
	Children []ReqNode `json:"children"`
}

// DeliveredReq is a requirement whose release gate has passed, in any version.
type DeliveredReq struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	Version string `json:"version"`
}

// ReqSet is the requirement tree of one product version, plus the backlog.
// Delivered is filled on the live master page only. A baseline snapshot leaves it empty.
type ReqSet struct {
	Version   []ReqNode      `json:"version"`
	Pool      []ReqNode      `json:"pool"`
	Delivered []DeliveredReq `json:"delivered"`
}

// TestFact is the testing row stored on a baseline and shown on the page.
type TestFact struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Cases    int    `json:"cases"`
	Run      string `json:"run,omitempty"`
	Passed   int    `json:"passed"`
	Failed   int    `json:"failed"`
	PassRate int    `json:"passRate"`
	OpenBugs int    `json:"openBugs"`
}

// MasterPage is the master-document screen. Viewing is "current" or a baseline id.
type MasterPage struct {
	Viewing          string           `json:"viewing"`
	Baseline         *BaselineView    `json:"baseline"`
	Baselines        []BaselineView   `json:"baselines"`
	AllowedActions   []string         `json:"allowedActions"`
	PrototypePreview bool             `json:"prototypePreview"`
	Docs             []MasterKindView `json:"docs"`
	Requirements     ReqSet           `json:"requirements"`
	Testing          []TestFact       `json:"testing"`
}

// MasterDiffLine is one markdown line. Op is same, add or del.
type MasterDiffLine struct {
	Op   string `json:"op"`
	Text string `json:"text"`
}

// MasterCompareDoc is one document on the compare screen.
type MasterCompareDoc struct {
	Kind  string           `json:"kind"`
	Left  *MasterDocView   `json:"left"`
	Right *MasterDocView   `json:"right"`
	Lines []MasterDiffLine `json:"lines"`
}

// ReqChange is one requirement that differs between two sets.
type ReqChange struct {
	Code           string   `json:"code"`
	Name           string   `json:"name"`
	Kind           string   `json:"kind"`
	NameBefore     string   `json:"nameBefore,omitempty"`
	NameAfter      string   `json:"nameAfter,omitempty"`
	PhaseBefore    string   `json:"phaseBefore,omitempty"`
	StatusBefore   string   `json:"statusBefore,omitempty"`
	PhaseAfter     string   `json:"phaseAfter,omitempty"`
	StatusAfter    string   `json:"statusAfter,omitempty"`
	ChildrenBefore []string `json:"childrenBefore"`
	ChildrenAfter  []string `json:"childrenAfter"`
}

// MasterCompare is a comparison of two baselines, a baseline and current, or two versions of one document.
type MasterCompare struct {
	LeftLabel    string             `json:"leftLabel"`
	RightLabel   string             `json:"rightLabel"`
	Docs         []MasterCompareDoc `json:"docs"`
	Requirements []ReqChange        `json:"requirements"`
}

// CompareQuery selects the two sides. Version numbers compare one document.
// Left and Right are a baseline id, a baseline name, or "current".
// An id is tried first. "current" is only the live page.
type CompareQuery struct {
	Left         string
	Right        string
	Kind         string
	LeftVersion  int
	RightVersion int
}

// MasterFile is a download. Format tells the HTTP layer which headers to send.
type MasterFile struct {
	SizeBytes int64
	Name      string
	Format    string
	Media     string
	Data      []byte
}

// MasterHint is the reminder on a review item. State is updated or missing.
type MasterHint struct {
	Kind  string `json:"kind"`
	State string `json:"state"`
	From  int    `json:"from"`
	To    int    `json:"to"`
}

// SubmitMasterDoc appends one version. The first submit of a kind creates the document.
func (s *Service) SubmitMasterDoc(ctx context.Context, actor Actor, project string, in MasterSubmit) (MasterDocView, error) {
	kind := strings.TrimSpace(in.Kind)
	if !domain.ValidDocKind(kind) {
		return MasterDocView{}, invalid("path.kind", "unknown master document")
	}
	note := strings.TrimSpace(in.Note)
	var payload []byte
	var err error
	if in.File != nil {
		if s.files.Dir == "" || s.files.MaxBytes < 1 {
			return MasterDocView{}, errors.New("file store is not configured")
		}
		in.FileName, err = cleanFilename(in.FileName)
		if err != nil {
			return MasterDocView{}, err
		}
		payload, err = io.ReadAll(io.LimitReader(in.File, s.files.MaxBytes+1))
		if err != nil {
			return MasterDocView{}, err
		}
		if int64(len(payload)) > s.files.MaxBytes {
			return MasterDocView{}, ErrTooLarge
		}
	}
	var out MasterDocView
	var created string
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := domain.ProjectAcceptsWrite(m.Project.Status); err != nil {
			return err
		}
		if err := domain.CanSubmitMasterDoc(m.Role, m.Agent); err != nil {
			return err
		}
		_, known, err := s.requirementCodes(ctx, q, m.Project.ID)
		if err != nil {
			return err
		}
		hasBody := in.File == nil && strings.TrimSpace(in.Body) != ""
		if err := domain.ValidateDocSubmit(note, in.Requirements, known, hasBody, in.File != nil); err != nil {
			return err
		}
		linked := cleanCodes(in.Requirements)
		format := domain.FormatMarkdown
		body := strings.TrimSpace(in.Body)
		var fileName, media, hash string
		var size int64
		if in.File != nil {
			format = domain.ClassifyUpload(kind, in.FileName)
			fileName = in.FileName
			media = in.Media
			if format == domain.FormatMarkdown {
				if !utf8.Valid(payload) {
					return invalid("body.file", "markdown must be utf-8")
				}
				body = string(payload)
				if strings.TrimSpace(body) == "" {
					return &domain.Violation{Code: domain.CodeStatusNotAllowed, Message: "send markdown or a file"}
				}
				fileName, media, hash, size = "", "", "", 0
			} else {
				body = ""
				sum := uploadHash(payload)
				existed := s.files.Exists(sum)
				saved, n, err := s.files.Save(bytes.NewReader(payload))
				if errors.Is(err, files.ErrTooLarge) {
					return ErrTooLarge
				}
				if err != nil {
					return err
				}
				hash, size = saved, n
				if !existed {
					created = saved
				}
				if media == "" || strings.EqualFold(media, "application/octet-stream") {
					media = mediaFor(format, fileName)
				}
				if format == domain.FormatZip {
					if err := extractPrototypeZip(s.files.Dir, hash, payload, domain.ZipByteLimit(s.files.MaxBytes)); err != nil {
						return err
					}
				}
			}
		} else if int64(len(body)) > s.files.MaxBytes && s.files.MaxBytes > 0 {
			return ErrTooLarge
		}
		if _, err := q.LockProject(ctx, m.Project.ID); err != nil {
			return err
		}
		doc, err := q.GetMasterDocByKind(ctx, storedb.GetMasterDocByKindParams{ProjectID: m.Project.ID, Kind: kind})
		if errors.Is(err, pgx.ErrNoRows) {
			doc, err = q.InsertMasterDoc(ctx, storedb.InsertMasterDocParams{ProjectID: m.Project.ID, Kind: kind})
		}
		if err != nil {
			return err
		}
		if _, err := q.LockMasterDoc(ctx, doc.ID); err != nil {
			return err
		}
		current := 0
		latest, err := q.LatestMasterVersion(ctx, doc.ID)
		if err == nil {
			current = int(latest.Number)
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		number, v := domain.NextDocVersion(current)
		if v != nil {
			return v
		}
		kindCol, userID, agentID := actorCols(actor)
		if kindCol == nil {
			return errors.New("master documents are submitted by a person or an AI")
		}
		row, err := q.InsertMasterVersion(ctx, storedb.InsertMasterVersionParams{
			DocID: doc.ID, ProjectID: m.Project.ID, Number: int32(number), Format: format,
			Body: body, FileName: fileName, FileSize: size, FileHash: hash, MediaType: media,
			Note: note, Requirements: linked, SubmitterKind: *kindCol, SubmitterUserID: userID, SubmitterAgentID: agentID,
		})
		if err != nil {
			return err
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: "master_doc.submitted", ObjectType: "master_doc", ObjectID: &doc.ID,
			Label:  kind + " v" + strconv.Itoa(number),
			Detail: map[string]any{"kind": kind, "version": number, "requirements": linked},
		}); err != nil {
			return err
		}
		names, err := s.masterNames(ctx, q, m.Project.ID)
		if err != nil {
			return err
		}
		out = s.docView(m.Project.Code, kind, row, names)
		return nil
	})
	if err != nil && created != "" {
		s.discardUpload(created)
	}
	return out, err
}

// discardUpload deletes a file this submit created and the prototype directory
// extracted from it. The caller does not pass a hash that was already stored.
func (s *Service) discardUpload(hash string) {
	if hash == "" || s.files.Dir == "" {
		return
	}
	_ = s.files.Remove(hash)
	master := filepath.Join(s.files.Dir, "master")
	_ = os.RemoveAll(filepath.Join(master, hash))
	_ = os.Remove(master)
}

func uploadHash(payload []byte) string {
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

// MasterPage loads the screen. baseline is empty for the live page, or a baseline id.
func (s *Service) MasterPage(ctx context.Context, actor Actor, project, baseline string) (MasterPage, error) {
	var out MasterPage
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		names, err := s.masterNames(ctx, q, m.Project.ID)
		if err != nil {
			return err
		}
		baselines, err := s.loadBaselines(ctx, q, m.Project.ID, names)
		if err != nil {
			return err
		}
		var chosen *BaselineView
		viewing := "current"
		if strings.TrimSpace(baseline) != "" {
			id, err := uuid.Parse(strings.TrimSpace(baseline))
			if err != nil {
				return invalid("query.baseline", "unknown baseline")
			}
			for i := range baselines {
				if baselines[i].ID == id.String() {
					chosen = &baselines[i]
					viewing = baselines[i].ID
				}
			}
			if chosen == nil {
				return ErrNotFound
			}
		}
		docs := make([]MasterKindView, 0, 4)
		for _, kind := range domain.DocKinds() {
			view, err := s.kindView(ctx, q, m.Project.Code, m.Project.ID, kind, names)
			if err != nil {
				return err
			}
			if chosen != nil {
				view.Current = nil
				for _, ref := range chosen.Docs {
					if ref.Kind == kind && ref.Version > 0 {
						for i := range view.History {
							if view.History[i].Version == ref.Version {
								item := view.History[i]
								view.Current = &item
							}
						}
					}
				}
			}
			docs = append(docs, view)
		}
		reqs := ReqSet{Version: []ReqNode{}, Pool: []ReqNode{}, Delivered: []DeliveredReq{}}
		testing := []TestFact{}
		if chosen != nil {
			row, err := q.GetBaselineInProject(ctx, storedb.GetBaselineInProjectParams{ID: uuid.MustParse(chosen.ID), ProjectID: m.Project.ID})
			if err != nil {
				return err
			}
			reqs, testing, err = decodeSnapshots(row.RequirementsSnapshot, row.TestingSnapshot)
			if err != nil {
				return err
			}
		} else {
			if version, err := s.resolveVersion(ctx, q, m.Project.ID, ""); err == nil {
				reqs, err = s.requirementSet(ctx, q, m.Project.ID, version.ID)
				if err != nil {
					return err
				}
				testing, err = s.testingFacts(ctx, q, m.Project.ID, version.ID)
				if err != nil {
					return err
				}
			}
			delivered, err := s.deliveredRequirements(ctx, q, m.Project.ID)
			if err != nil {
				return err
			}
			reqs.Delivered = delivered
		}
		actions := []string{}
		if domain.ProjectAcceptsWrite(m.Project.Status) == nil && domain.CanSubmitMasterDoc(m.Role, m.Agent) == nil {
			actions = append(actions, "submit")
		}
		if domain.ProjectAcceptsWrite(m.Project.Status) == nil && m.canCreateBaseline() == nil {
			actions = append(actions, "baseline")
		}
		out = MasterPage{
			Viewing: viewing, Baseline: chosen, Baselines: baselines, AllowedActions: m.shown(actions),
			PrototypePreview: s.prototypeURL != "" && s.appSecret != "",
			Docs:             docs, Requirements: reqs, Testing: testing,
		}
		return nil
	})
	return out, err
}

// ListBaselines returns every baseline in the project, oldest first.
func (s *Service) ListBaselines(ctx context.Context, actor Actor, project string) ([]BaselineView, error) {
	var out []BaselineView
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		names, err := s.masterNames(ctx, q, m.Project.ID)
		if err != nil {
			return err
		}
		out, err = s.loadBaselines(ctx, q, m.Project.ID, names)
		return err
	})
	if out == nil {
		out = []BaselineView{}
	}
	return out, err
}

func (m membership) canCreateBaseline() *domain.Violation {
	if m.Agent {
		return domain.AllowDelegation(m.Role, m.AgentGrants.CreateBaselines)
	}
	return domain.CanCreateBaseline(m.Role, m.Agent)
}

// CreateBaseline takes a manual baseline of the latest open version, or of version when set.
func (s *Service) CreateBaseline(ctx context.Context, actor Actor, project, name, version string) (BaselineView, error) {
	var out BaselineView
	err := s.tx(ctx, map[string]string{"baseline_project_name_key": "body.name"}, func(q *storedb.Queries) error {
		m, err := s.enterWrite(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := domain.ProjectAcceptsWrite(m.Project.Status); err != nil {
			return err
		}
		if err := m.canCreateBaseline(); err != nil {
			return err
		}
		ver, err := s.resolveVersion(ctx, q, m.Project.ID, strings.TrimSpace(version))
		if err != nil {
			return err
		}
		locked, err := q.LockVersion(ctx, storedb.LockVersionParams{ID: ver.ID, ProjectID: m.Project.ID})
		if err != nil {
			return err
		}
		taken, err := q.BaselineNameTaken(ctx, storedb.BaselineNameTakenParams{ProjectID: m.Project.ID, Name: strings.TrimSpace(name)})
		if err != nil {
			return err
		}
		clean, v := domain.CheckBaselineName(name, taken)
		if v != nil {
			if taken {
				return &AlreadyExistsError{Location: "body.name", Constraint: "baseline_project_name_key"}
			}
			return v
		}
		row, err := s.insertBaseline(ctx, q, actor, m.Project.ID, locked, clean, domain.BaselineManual)
		if err != nil {
			return err
		}
		names, err := s.masterNames(ctx, q, m.Project.ID)
		if err != nil {
			return err
		}
		out, err = s.baselineView(ctx, q, row, locked.Code, names)
		return err
	})
	return out, err
}

// ReadMasterDoc returns one version. version 0 and an empty baseline mean the current version.
// A baseline name selects the version that baseline recorded for the kind.
func (s *Service) ReadMasterDoc(ctx context.Context, actor Actor, project, kind string, version int, baseline string) (MasterDocView, error) {
	kind = strings.TrimSpace(kind)
	if !domain.ValidDocKind(kind) {
		return MasterDocView{}, invalid("body.kind", "unknown master document")
	}
	if version > 0 && strings.TrimSpace(baseline) != "" {
		return MasterDocView{}, invalid("body.version", "pass a version or a baseline, not both")
	}
	var out MasterDocView
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		number := version
		if strings.TrimSpace(baseline) != "" {
			row, err := q.GetBaselineByName(ctx, storedb.GetBaselineByNameParams{ProjectID: m.Project.ID, Name: strings.TrimSpace(baseline)})
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
			docs, err := q.ListBaselineDocs(ctx, row.ID)
			if err != nil {
				return err
			}
			number = 0
			for _, doc := range docs {
				if doc.Kind == kind && doc.VersionNumber != nil {
					number = int(*doc.VersionNumber)
				}
			}
			if number == 0 {
				return ErrNotFound
			}
		}
		view, err := s.kindView(ctx, q, m.Project.Code, m.Project.ID, kind, nameBook{})
		if err != nil {
			return err
		}
		if number == 0 {
			if view.Current == nil {
				return ErrNotFound
			}
			out = *view.Current
			return nil
		}
		for _, item := range view.History {
			if item.Version == number {
				out = item
				return nil
			}
		}
		return ErrNotFound
	})
	return out, err
}

// CompareMasterDocs compares two baselines, a baseline and current, or two versions of one kind.
func (s *Service) CompareMasterDocs(ctx context.Context, actor Actor, project string, query CompareQuery) (MasterCompare, error) {
	byVersion := query.Kind != "" || query.LeftVersion > 0 || query.RightVersion > 0
	byBaseline := query.Left != "" || query.Right != ""
	if byVersion == byBaseline {
		return MasterCompare{}, invalid("query.left", "compare two baselines or two versions")
	}
	var out MasterCompare
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		names, err := s.masterNames(ctx, q, m.Project.ID)
		if err != nil {
			return err
		}
		if byVersion {
			if !domain.ValidDocKind(query.Kind) || query.LeftVersion < 1 || query.RightVersion < 1 {
				return invalid("query.kind", "compare two versions of one master document")
			}
			view, err := s.kindView(ctx, q, m.Project.Code, m.Project.ID, query.Kind, names)
			if err != nil {
				return err
			}
			left := findVersion(view.History, query.LeftVersion)
			right := findVersion(view.History, query.RightVersion)
			if left == nil || right == nil {
				return ErrNotFound
			}
			out = MasterCompare{
				LeftLabel: strconv.Itoa(query.LeftVersion), RightLabel: strconv.Itoa(query.RightVersion),
				Docs: []MasterCompareDoc{{
					Kind: query.Kind, Left: left, Right: right, Lines: diffViews(left, right),
				}},
				Requirements: []ReqChange{},
			}
			return nil
		}
		left, leftSet, _, err := s.compareSide(ctx, q, m, names, query.Left, query.Right)
		if err != nil {
			return err
		}
		right, rightSet, _, err := s.compareSide(ctx, q, m, names, query.Right, query.Left)
		if err != nil {
			return err
		}
		docs := make([]MasterCompareDoc, 0, 4)
		for _, kind := range domain.DocKinds() {
			pair := MasterCompareDoc{Kind: kind, Lines: []MasterDiffLine{}}
			if n := left.nums[kind]; n > 0 {
				item := findVersion(left.history[kind], n)
				pair.Left = item
			}
			if n := right.nums[kind]; n > 0 {
				item := findVersion(right.history[kind], n)
				pair.Right = item
			}
			pair.Lines = diffViews(pair.Left, pair.Right)
			docs = append(docs, pair)
		}
		out = MasterCompare{
			LeftLabel: left.label, RightLabel: right.label, Docs: docs,
			Requirements: diffReqSets(leftSet, rightSet),
		}
		return nil
	})
	return out, err
}

// OpenMasterFile returns the bytes of one version for a member who can view the project.
func (s *Service) OpenMasterFile(ctx context.Context, actor Actor, project, kind string, number int) (MasterFile, error) {
	return s.OpenMasterFileRange(ctx, actor, project, kind, number, FileRange{})
}

// OpenMasterFileRange reads a byte range of a single version.
func (s *Service) OpenMasterFileRange(ctx context.Context, actor Actor, project, kind string, number int, part FileRange) (MasterFile, error) {
	if !domain.ValidDocKind(kind) || number < 1 {
		return MasterFile{}, invalid("path.kind", "unknown master document")
	}
	var out MasterFile
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		doc, err := q.GetMasterDocByKind(ctx, storedb.GetMasterDocByKindParams{ProjectID: m.Project.ID, Kind: kind})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		row, err := q.GetMasterVersionByNumber(ctx, storedb.GetMasterVersionByNumberParams{DocID: doc.ID, Number: int32(number)})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		out.Format = row.Format
		out.Media = row.MediaType
		out.Name = row.FileName
		if row.Format == domain.FormatMarkdown {
			if out.Name == "" {
				out.Name = kind + ".md"
			}
			out.SizeBytes = int64(len(row.Body))
			out.Data, err = part.Read(strings.NewReader(row.Body), out.SizeBytes)
			return err
		}
		if row.FileHash == "" {
			return ErrNotFound
		}
		file, err := s.files.Open(row.FileHash)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return ErrNotFound
			}
			return err
		}
		defer file.Close()
		out.SizeBytes = row.FileSize
		out.Data, err = part.Read(file, out.SizeBytes)
		return err
	})
	return out, err
}

// OpenMasterPreview serves one file of a prototype version. raw is "{number}/index.html".
// The caller has already checked the preview token.
func (s *Service) OpenMasterPreview(ctx context.Context, project, raw string) ([]byte, error) {
	numberRaw, rest, _ := strings.Cut(raw, "/")
	number, err := strconv.Atoi(numberRaw)
	if err != nil || number < 1 {
		return nil, ErrNotFound
	}
	if rest == "" {
		rest = "index.html"
	}
	var row storedb.MasterDocVersion
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		projectRow, err := q.GetProjectByCode(ctx, project)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		doc, err := q.GetMasterDocByKind(ctx, storedb.GetMasterDocByKindParams{ProjectID: projectRow.ID, Kind: domain.DocPrototype})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		row, err = q.GetMasterVersionByNumber(ctx, storedb.GetMasterVersionByNumberParams{DocID: doc.ID, Number: int32(number)})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	switch row.Format {
	case domain.FormatHTML:
		if rest != "index.html" || row.FileHash == "" {
			return nil, ErrNotFound
		}
		file, err := s.files.Open(row.FileHash)
		if err != nil {
			return nil, ErrNotFound
		}
		defer file.Close()
		return io.ReadAll(file)
	case domain.FormatZip:
		return readUnder(filepath.Join(s.files.Dir, "master", row.FileHash), rest)
	default:
		return nil, ErrNotFound
	}
}

func (s *Service) maybeDesignBaseline(ctx context.Context, q *storedb.Queries, actor Actor, projectID, versionID uuid.UUID) error {
	if versionID == uuid.Nil {
		return nil
	}
	locked, err := q.LockVersion(ctx, storedb.LockVersionParams{ID: versionID, ProjectID: projectID})
	if err != nil {
		return err
	}
	_, err = q.FindBaselineByTrigger(ctx, storedb.FindBaselineByTriggerParams{VersionID: versionID, Trigger: domain.BaselineDesignPassed})
	already := err == nil
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	if err != nil {
		return err
	}
	phases, err := q.ListPhasesForVersion(ctx, storedb.ListPhasesForVersionParams{VersionID: &versionID, Phase: string(domain.PhaseDesign)})
	if err != nil {
		return err
	}
	statuses := make([]domain.Status, 0, len(phases))
	for _, phase := range phases {
		statuses = append(statuses, domain.Status(phase.Status))
	}
	if !domain.DesignBaselineDue(statuses, already) {
		return nil
	}
	return s.takeAutoBaseline(ctx, q, actor, projectID, locked, domain.DesignSignedName(locked.Code), domain.BaselineDesignPassed)
}

func (s *Service) maybeCloseBaseline(ctx context.Context, q *storedb.Queries, actor Actor, projectID uuid.UUID, locked storedb.Version) error {
	_, err := q.FindBaselineByTrigger(ctx, storedb.FindBaselineByTriggerParams{VersionID: locked.ID, Trigger: domain.BaselineVersionClosed})
	if err == nil {
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	return s.takeAutoBaseline(ctx, q, actor, projectID, locked, domain.VersionClosedName(locked.Code), domain.BaselineVersionClosed)
}

func (s *Service) takeAutoBaseline(ctx context.Context, q *storedb.Queries, actor Actor, projectID uuid.UUID, locked storedb.Version, base, trigger string) error {
	name, err := s.freeBaselineName(ctx, q, projectID, base)
	if err != nil || name == "" {
		return err
	}
	_, err = s.insertBaseline(ctx, q, actor, projectID, locked, name, trigger)
	if err == nil {
		return nil
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return nil
	}
	return err
}

func (s *Service) freeBaselineName(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, base string) (string, error) {
	for i := 1; i < 50; i++ {
		name := base
		if i > 1 {
			name = base + " (" + strconv.Itoa(i) + ")"
		}
		if utf8.RuneCountInString(name) > domain.MaxBaselineName {
			return "", nil
		}
		taken, err := q.BaselineNameTaken(ctx, storedb.BaselineNameTakenParams{ProjectID: projectID, Name: name})
		if err != nil {
			return "", err
		}
		if !taken {
			return name, nil
		}
	}
	return "", nil
}

func (s *Service) insertBaseline(ctx context.Context, q *storedb.Queries, actor Actor, projectID uuid.UUID, locked storedb.Version, name, trigger string) (storedb.Baseline, error) {
	reqs, err := s.requirementSet(ctx, q, projectID, locked.ID)
	if err != nil {
		return storedb.Baseline{}, err
	}
	testing, err := s.testingFacts(ctx, q, projectID, locked.ID)
	if err != nil {
		return storedb.Baseline{}, err
	}
	reqRaw, err := json.Marshal(reqs)
	if err != nil {
		return storedb.Baseline{}, err
	}
	testRaw, err := json.Marshal(testing)
	if err != nil {
		return storedb.Baseline{}, err
	}
	kindCol, userID, agentID := actorCols(actor)
	if kindCol == nil {
		return storedb.Baseline{}, errors.New("a baseline needs a person or an AI")
	}
	row, err := q.InsertBaseline(ctx, storedb.InsertBaselineParams{
		ProjectID: projectID, VersionID: locked.ID, Name: name, Trigger: trigger,
		ActorKind: *kindCol, ActorUserID: userID, ActorAgentID: agentID,
		RequirementsSnapshot: reqRaw, TestingSnapshot: testRaw,
	})
	if err != nil {
		return storedb.Baseline{}, err
	}
	for _, kind := range domain.DocKinds() {
		var number *int32
		doc, err := q.GetMasterDocByKind(ctx, storedb.GetMasterDocByKindParams{ProjectID: projectID, Kind: kind})
		if err == nil {
			latest, err := q.LatestMasterVersion(ctx, doc.ID)
			if err == nil {
				n := latest.Number
				number = &n
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return storedb.Baseline{}, err
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return storedb.Baseline{}, err
		}
		if err := q.InsertBaselineDoc(ctx, storedb.InsertBaselineDocParams{BaselineID: row.ID, Kind: kind, VersionNumber: number}); err != nil {
			return storedb.Baseline{}, err
		}
	}
	if err := s.record(ctx, q, actor, ActivityInput{
		ProjectID: &projectID, Action: "baseline.created", ObjectType: "baseline", ObjectID: &row.ID, Label: name,
		Detail: map[string]any{"trigger": trigger, "version": locked.Code},
	}); err != nil {
		return storedb.Baseline{}, err
	}
	return row, nil
}

func (s *Service) recordApprovedVersions(ctx context.Context, q *storedb.Queries, projectID, reviewID uuid.UUID) error {
	for _, kind := range domain.DocKinds() {
		var number *int32
		doc, err := q.GetMasterDocByKind(ctx, storedb.GetMasterDocByKindParams{ProjectID: projectID, Kind: kind})
		if err == nil {
			latest, err := q.LatestMasterVersion(ctx, doc.ID)
			if err == nil {
				n := latest.Number
				number = &n
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err := q.InsertReviewMaster(ctx, storedb.InsertReviewMasterParams{ReviewID: reviewID, Kind: kind, VersionNumber: number}); err != nil {
			return err
		}
	}
	return nil
}

// currentMasterDocs is the four master documents as they are now.
// Version 0 means that kind has no version yet.
func (s *Service) currentMasterDocs(ctx context.Context, q *storedb.Queries, projectID uuid.UUID) ([]MasterRef, error) {
	out := make([]MasterRef, 0, len(domain.DocKinds()))
	for _, kind := range domain.DocKinds() {
		version := 0
		doc, err := q.GetMasterDocByKind(ctx, storedb.GetMasterDocByKindParams{ProjectID: projectID, Kind: kind})
		if err == nil {
			latest, err := q.LatestMasterVersion(ctx, doc.ID)
			if err == nil {
				version = int(latest.Number)
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return nil, err
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		out = append(out, MasterRef{Kind: kind, Version: version})
	}
	return out, nil
}

func (s *Service) approvedDocs(ctx context.Context, q *storedb.Queries, reviewID uuid.UUID) ([]MasterRef, error) {
	rows, err := q.ListReviewMaster(ctx, reviewID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []MasterRef{}, nil
	}
	byKind := map[string]int{}
	for _, row := range rows {
		if row.VersionNumber != nil {
			byKind[row.Kind] = int(*row.VersionNumber)
		}
	}
	out := make([]MasterRef, 0, 4)
	for _, kind := range domain.DocKinds() {
		out = append(out, MasterRef{Kind: kind, Version: byKind[kind]})
	}
	return out, nil
}

func (s *Service) masterHint(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, req storedb.Requirement, phase string) (*MasterHint, error) {
	hint, ok := domain.MasterDocHint(req.AffectedDocs, domain.Phase(phase), 0, 0)
	if !ok {
		return nil, nil
	}
	doc, err := q.GetMasterDocByKind(ctx, storedb.GetMasterDocByKindParams{ProjectID: projectID, Kind: hint.Kind})
	if errors.Is(err, pgx.ErrNoRows) {
		return &MasterHint{Kind: hint.Kind, State: hint.State, From: hint.From, To: hint.To}, nil
	}
	if err != nil {
		return nil, err
	}
	versions, err := q.ListMasterVersions(ctx, doc.ID)
	if err != nil {
		return nil, err
	}
	before, later := 0, 0
	for _, version := range versions {
		if !version.CreatedAt.After(req.CreatedAt) {
			if int(version.Number) > before {
				before = int(version.Number)
			}
			continue
		}
		if containsCode(version.Requirements, req.Code) && int(version.Number) > later {
			later = int(version.Number)
		}
	}
	hint, ok = domain.MasterDocHint(req.AffectedDocs, domain.Phase(phase), before, later)
	if !ok {
		return nil, nil
	}
	return &MasterHint{Kind: hint.Kind, State: hint.State, From: hint.From, To: hint.To}, nil
}

func (s *Service) requirementCodes(ctx context.Context, q *storedb.Queries, projectID uuid.UUID) ([]string, map[string]struct{}, error) {
	rows, err := q.ListRequirementRefs(ctx, projectID)
	if err != nil {
		return nil, nil, err
	}
	known := make(map[string]struct{}, len(rows))
	codes := make([]string, 0, len(rows))
	for _, row := range rows {
		known[row.Code] = struct{}{}
		codes = append(codes, row.Code)
	}
	return codes, known, nil
}

func (s *Service) kindView(ctx context.Context, q *storedb.Queries, project string, projectID uuid.UUID, kind string, names nameBook) (MasterKindView, error) {
	view := MasterKindView{Kind: kind, History: []MasterDocView{}}
	if names.user == nil && names.agent == nil {
		var err error
		names, err = s.masterNames(ctx, q, projectID)
		if err != nil {
			return view, err
		}
	}
	doc, err := q.GetMasterDocByKind(ctx, storedb.GetMasterDocByKindParams{ProjectID: projectID, Kind: kind})
	if errors.Is(err, pgx.ErrNoRows) {
		return view, nil
	}
	if err != nil {
		return view, err
	}
	rows, err := q.ListMasterVersions(ctx, doc.ID)
	if err != nil {
		return view, err
	}
	for i := len(rows) - 1; i >= 0; i-- {
		view.History = append(view.History, s.docView(project, kind, rows[i], names))
	}
	if len(view.History) > 0 {
		current := view.History[0]
		view.Current = &current
	}
	return view, nil
}

func (s *Service) docView(project, kind string, row storedb.MasterDocVersion, names nameBook) MasterDocView {
	reqs := row.Requirements
	if reqs == nil {
		reqs = []string{}
	}
	view := MasterDocView{
		Kind: kind, Version: int(row.Number), Format: row.Format, Note: row.Note,
		FileName: row.FileName, FileSize: row.FileSize, Requirements: reqs,
		DownloadURL: "/api/projects/" + project + "/master-docs/" + kind + "/versions/" + strconv.Itoa(int(row.Number)) + "/file",
		Submitter:   names.actor(row.SubmitterKind, row.SubmitterUserID, row.SubmitterAgentID),
		CreatedAt:   row.CreatedAt.UTC().Format(time.RFC3339),
	}
	if row.Format == domain.FormatMarkdown {
		view.Body = row.Body
		if html, err := render.HTML(row.Body); err == nil {
			view.HTML = html
		}
	}
	if kind == domain.DocPrototype && (row.Format == domain.FormatHTML || row.Format == domain.FormatZip) {
		view.PreviewURL = s.previewURL(domain.DocPrototype, project, "m/"+strconv.Itoa(int(row.Number))+"/index.html")
	}
	return view
}

type nameBook struct {
	user  map[uuid.UUID]string
	agent map[uuid.UUID]string
	owner map[uuid.UUID]string
}

func (n nameBook) actor(kind string, userID, agentID *uuid.UUID) MasterActor {
	actor := MasterActor{Kind: kind}
	switch kind {
	case string(KindHuman):
		if userID != nil {
			actor.Name = n.user[*userID]
		}
	case string(KindAgent):
		if agentID != nil {
			actor.Name = n.agent[*agentID]
			actor.OwnerName = n.owner[*agentID]
		}
	}
	return actor
}

func (s *Service) masterNames(ctx context.Context, q *storedb.Queries, projectID uuid.UUID) (nameBook, error) {
	rows, err := q.ListProjectMembers(ctx, projectID)
	if err != nil {
		return nameBook{}, err
	}
	book := nameBook{user: map[uuid.UUID]string{}, agent: map[uuid.UUID]string{}, owner: map[uuid.UUID]string{}}
	for _, row := range rows {
		if row.UserID != nil {
			book.user[*row.UserID] = row.DisplayName
		}
		if row.AgentID != nil {
			book.agent[*row.AgentID] = row.DisplayName
			book.owner[*row.AgentID] = row.OwnerName
		}
	}
	return book, nil
}

func (s *Service) loadBaselines(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, names nameBook) ([]BaselineView, error) {
	rows, err := q.ListBaselinesByProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	out := make([]BaselineView, 0, len(rows))
	for _, row := range rows {
		code, err := q.VersionCode(ctx, row.VersionID)
		if err != nil {
			return nil, err
		}
		view, err := s.baselineView(ctx, q, row, code, names)
		if err != nil {
			return nil, err
		}
		out = append(out, view)
	}
	return out, nil
}

func (s *Service) baselineView(ctx context.Context, q *storedb.Queries, row storedb.Baseline, version string, names nameBook) (BaselineView, error) {
	docs, err := q.ListBaselineDocs(ctx, row.ID)
	if err != nil {
		return BaselineView{}, err
	}
	return BaselineView{
		ID: row.ID.String(), Name: row.Name, Trigger: row.Trigger, Version: version,
		At:    row.CreatedAt.UTC().Format(time.RFC3339),
		Actor: names.actor(row.ActorKind, row.ActorUserID, row.ActorAgentID),
		Docs:  docRefs(docs),
	}, nil
}

func docRefs(rows []storedb.BaselineDoc) []MasterRef {
	byKind := map[string]int{}
	for _, row := range rows {
		if row.VersionNumber != nil {
			byKind[row.Kind] = int(*row.VersionNumber)
		}
	}
	out := make([]MasterRef, 0, 4)
	for _, kind := range domain.DocKinds() {
		out = append(out, MasterRef{Kind: kind, Version: byKind[kind]})
	}
	return out
}

type builtReq struct {
	id       uuid.UUID
	code     string
	name     string
	relation string
	number   int32
	version  *uuid.UUID
	parent   *uuid.UUID
	status   map[domain.Phase]domain.Status
}

func (s *Service) requirementSet(ctx context.Context, q *storedb.Queries, projectID, versionID uuid.UUID) (ReqSet, error) {
	rows, err := q.ListRequirementNodes(ctx, projectID)
	if err != nil {
		return ReqSet{}, err
	}
	byID := map[uuid.UUID]*builtReq{}
	var order []uuid.UUID
	kids := map[uuid.UUID][]uuid.UUID{}
	for _, row := range rows {
		item := byID[row.ID]
		if item == nil {
			item = &builtReq{
				id: row.ID, code: row.Code, name: row.Name, relation: row.Relation, number: row.Number,
				version: row.VersionID, parent: row.RelatedRequirementID, status: map[domain.Phase]domain.Status{},
			}
			byID[row.ID] = item
			order = append(order, row.ID)
			if row.RelatedRequirementID != nil {
				kids[*row.RelatedRequirementID] = append(kids[*row.RelatedRequirementID], row.ID)
			}
		}
		item.status[domain.Phase(row.Phase)] = domain.Status(row.Status)
	}
	for id := range kids {
		sort.Slice(kids[id], func(i, j int) bool {
			return byID[kids[id][i]].number < byID[kids[id][j]].number
		})
	}
	inVersion := map[uuid.UUID]bool{}
	for _, item := range byID {
		if item.version != nil && *item.version == versionID {
			inVersion[item.id] = true
		}
	}
	var roots []uuid.UUID
	for _, id := range order {
		item := byID[id]
		if !inVersion[id] {
			continue
		}
		if item.parent == nil || byID[*item.parent] == nil || !inVersion[*item.parent] {
			roots = append(roots, id)
		}
	}
	shown := map[uuid.UUID]bool{}
	set := ReqSet{Version: []ReqNode{}, Pool: []ReqNode{}, Delivered: []DeliveredReq{}}
	for _, id := range roots {
		if shown[id] {
			continue
		}
		set.Version = append(set.Version, nestReq(byID, kids, id, shown))
	}
	for _, id := range order {
		item := byID[id]
		if item.version != nil || shown[id] {
			continue
		}
		if item.parent != nil && byID[*item.parent] != nil && byID[*item.parent].version == nil && !shown[*item.parent] {
			continue
		}
		set.Pool = append(set.Pool, nestReq(byID, kids, id, shown))
	}
	return set, nil
}

func (s *Service) deliveredRequirements(ctx context.Context, q *storedb.Queries, projectID uuid.UUID) ([]DeliveredReq, error) {
	rows, err := q.ListReleasedRequirements(ctx, projectID)
	if err != nil {
		return nil, err
	}
	out := make([]DeliveredReq, 0, len(rows))
	for _, row := range rows {
		out = append(out, DeliveredReq{Code: row.Code, Name: row.Name, Version: row.VersionCode})
	}
	return out, nil
}

func nestReq(byID map[uuid.UUID]*builtReq, kids map[uuid.UUID][]uuid.UUID, id uuid.UUID, shown map[uuid.UUID]bool) ReqNode {
	item := byID[id]
	shown[id] = true
	phase, status := phaseNow(item.status)
	node := ReqNode{Code: item.code, Name: item.name, Phase: phase, Status: status, Relation: item.relation, Children: []ReqNode{}}
	for _, child := range kids[id] {
		if shown[child] || byID[child] == nil {
			continue
		}
		node.Children = append(node.Children, nestReq(byID, kids, child, shown))
	}
	return node
}

func phaseNow(status map[domain.Phase]domain.Status) (string, string) {
	ordered := make([]domain.Status, 0, len(domain.AllPhases()))
	for _, phase := range domain.AllPhases() {
		ordered = append(ordered, status[phase])
	}
	idx, ok := domain.CurrentIndex(ordered)
	phases := domain.AllPhases()
	if !ok {
		if len(phases) == 0 {
			return "", ""
		}
		last := phases[len(phases)-1]
		return string(last), string(status[last])
	}
	return string(phases[idx]), string(status[phases[idx]])
}

func (s *Service) testingFacts(ctx context.Context, q *storedb.Queries, projectID, versionID uuid.UUID) ([]TestFact, error) {
	reqs, err := q.ListRequirementsByVersion(ctx, storedb.ListRequirementsByVersionParams{ProjectID: projectID, VersionID: &versionID})
	if err != nil {
		return nil, err
	}
	graph, err := s.loadTestGraph(ctx, q, projectID)
	if err != nil {
		return nil, err
	}
	out := make([]TestFact, 0, len(reqs))
	for _, req := range reqs {
		passed, failed, cases := requirementResults(graph, versionID, req.ID)
		fact := TestFact{
			Code: req.Code, Name: req.Name, Cases: cases, Passed: passed, Failed: failed,
			PassRate: domain.PassRate(passed, failed), OpenBugs: openBugCount(graph, req.ID),
		}
		ids := map[uuid.UUID]bool{}
		for _, row := range graph.cases {
			if row.RequirementID != nil && *row.RequirementID == req.ID {
				ids[row.ID] = true
			}
		}
		if run, ok := latestRequirementRun(graph, versionID, ids); ok {
			fact.Run = run.Code
		}
		out = append(out, fact)
	}
	return out, nil
}

type compareSide struct {
	label   string
	nums    map[string]int
	history map[string][]MasterDocView
}

func (s *Service) compareSide(ctx context.Context, q *storedb.Queries, m membership, names nameBook, which, other string) (compareSide, ReqSet, uuid.UUID, error) {
	side := compareSide{nums: map[string]int{}, history: map[string][]MasterDocView{}}
	for _, kind := range domain.DocKinds() {
		view, err := s.kindView(ctx, q, m.Project.Code, m.Project.ID, kind, names)
		if err != nil {
			return side, ReqSet{}, uuid.Nil, err
		}
		side.history[kind] = view.History
		if view.Current != nil {
			side.nums[kind] = view.Current.Version
		}
	}
	which = strings.TrimSpace(which)
	if which == "" {
		return side, ReqSet{}, uuid.Nil, invalid("query.left", "unknown baseline")
	}
	if which == "current" {
		side.label = "current"
		versionID, err := s.compareVersion(ctx, q, m.Project.ID, other)
		if err != nil {
			var bad *ValidationError
			if errors.As(err, &bad) {
				return side, ReqSet{Version: []ReqNode{}, Pool: []ReqNode{}}, uuid.Nil, nil
			}
			return side, ReqSet{}, uuid.Nil, err
		}
		set, err := s.requirementSet(ctx, q, m.Project.ID, versionID)
		return side, set, versionID, err
	}
	row, err := s.baselineByRef(ctx, q, m.Project.ID, which)
	if err != nil {
		return side, ReqSet{}, uuid.Nil, err
	}
	docs, err := q.ListBaselineDocs(ctx, row.ID)
	if err != nil {
		return side, ReqSet{}, uuid.Nil, err
	}
	side.label = row.Name
	side.nums = map[string]int{}
	for _, doc := range docs {
		if doc.VersionNumber != nil {
			side.nums[doc.Kind] = int(*doc.VersionNumber)
		}
	}
	set, _, err := decodeSnapshots(row.RequirementsSnapshot, nil)
	return side, set, row.VersionID, err
}

func (s *Service) compareVersion(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, other string) (uuid.UUID, error) {
	other = strings.TrimSpace(other)
	if other != "" && other != "current" {
		row, err := s.baselineByRef(ctx, q, projectID, other)
		if err == nil {
			return row.VersionID, nil
		}
		if !errors.Is(err, ErrNotFound) {
			return uuid.Nil, err
		}
	}
	version, err := s.resolveVersion(ctx, q, projectID, "")
	if err != nil {
		return uuid.Nil, err
	}
	return version.ID, nil
}

// baselineByRef finds a baseline by id, then by name. "current" is not a name.
func (s *Service) baselineByRef(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, ref string) (storedb.Baseline, error) {
	ref = strings.TrimSpace(ref)
	if id, err := uuid.Parse(ref); err == nil {
		row, err := q.GetBaselineInProject(ctx, storedb.GetBaselineInProjectParams{ID: id, ProjectID: projectID})
		if err == nil {
			return row, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return storedb.Baseline{}, err
		}
	}
	row, err := q.GetBaselineByName(ctx, storedb.GetBaselineByNameParams{ProjectID: projectID, Name: ref})
	if errors.Is(err, pgx.ErrNoRows) {
		return storedb.Baseline{}, ErrNotFound
	}
	if err != nil {
		return storedb.Baseline{}, err
	}
	return row, nil
}

func decodeSnapshots(reqs, testing []byte) (ReqSet, []TestFact, error) {
	set := ReqSet{Version: []ReqNode{}, Pool: []ReqNode{}}
	facts := []TestFact{}
	if len(reqs) > 0 {
		if err := json.Unmarshal(reqs, &set); err != nil {
			return set, facts, err
		}
	}
	if set.Version == nil {
		set.Version = []ReqNode{}
	}
	if set.Pool == nil {
		set.Pool = []ReqNode{}
	}
	if set.Delivered == nil {
		set.Delivered = []DeliveredReq{}
	}
	if len(testing) > 0 {
		if err := json.Unmarshal(testing, &facts); err != nil {
			return set, facts, err
		}
	}
	if facts == nil {
		facts = []TestFact{}
	}
	return set, facts, nil
}

func findVersion(items []MasterDocView, number int) *MasterDocView {
	for i := range items {
		if items[i].Version == number {
			item := items[i]
			return &item
		}
	}
	return nil
}

func diffViews(left, right *MasterDocView) []MasterDiffLine {
	if left == nil || right == nil || left.Format != domain.FormatMarkdown || right.Format != domain.FormatMarkdown {
		return []MasterDiffLine{}
	}
	lines := domain.LineDiff(left.Body, right.Body)
	out := make([]MasterDiffLine, 0, len(lines))
	for _, line := range lines {
		out = append(out, MasterDiffLine{Op: line.Op, Text: line.Text})
	}
	return out
}

type flatReq struct {
	name     string
	phase    string
	status   string
	children []string
}

func diffReqSets(left, right ReqSet) []ReqChange {
	a := flattenReqs(left)
	b := flattenReqs(right)
	codes := map[string]struct{}{}
	for code := range a {
		codes[code] = struct{}{}
	}
	for code := range b {
		codes[code] = struct{}{}
	}
	ordered := make([]string, 0, len(codes))
	for code := range codes {
		ordered = append(ordered, code)
	}
	sort.Strings(ordered)
	out := make([]ReqChange, 0)
	for _, code := range ordered {
		before, hasBefore := a[code]
		after, hasAfter := b[code]
		switch {
		case hasAfter && !hasBefore:
			out = append(out, ReqChange{
				Code: code, Name: after.name, Kind: "added", NameAfter: after.name,
				PhaseAfter: after.phase, StatusAfter: after.status,
				ChildrenBefore: []string{}, ChildrenAfter: append([]string{}, after.children...),
			})
		case hasBefore && !hasAfter:
			out = append(out, ReqChange{
				Code: code, Name: before.name, Kind: "removed", NameBefore: before.name,
				PhaseBefore: before.phase, StatusBefore: before.status,
				ChildrenBefore: append([]string{}, before.children...), ChildrenAfter: []string{},
			})
		case before.name != after.name || before.phase != after.phase || before.status != after.status || !sameCodes(before.children, after.children):
			out = append(out, ReqChange{
				Code: code, Name: after.name, Kind: "changed",
				NameBefore: before.name, NameAfter: after.name,
				PhaseBefore: before.phase, StatusBefore: before.status,
				PhaseAfter: after.phase, StatusAfter: after.status,
				ChildrenBefore: append([]string{}, before.children...),
				ChildrenAfter:  append([]string{}, after.children...),
			})
		}
	}
	return out
}

func flattenReqs(set ReqSet) map[string]flatReq {
	out := map[string]flatReq{}
	var walk func(ReqNode)
	walk = func(node ReqNode) {
		if _, ok := out[node.Code]; ok {
			return
		}
		kids := make([]string, 0, len(node.Children))
		for _, child := range node.Children {
			kids = append(kids, child.Code)
		}
		out[node.Code] = flatReq{name: node.Name, phase: node.Phase, status: node.Status, children: kids}
		for _, child := range node.Children {
			walk(child)
		}
	}
	for _, node := range set.Version {
		walk(node)
	}
	for _, node := range set.Pool {
		walk(node)
	}
	return out
}

func sameCodes(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	a := append([]string{}, left...)
	b := append([]string{}, right...)
	sort.Strings(a)
	sort.Strings(b)
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func containsCode(codes []string, code string) bool {
	for _, item := range codes {
		if item == code {
			return true
		}
	}
	return false
}

func mediaFor(format, name string) string {
	switch format {
	case domain.FormatPDF:
		return "application/pdf"
	case domain.FormatZip:
		return "application/zip"
	case domain.FormatHTML:
		return "text/html"
	case domain.FormatImage:
		switch strings.ToLower(path.Ext(name)) {
		case ".png":
			return "image/png"
		case ".gif":
			return "image/gif"
		case ".webp":
			return "image/webp"
		default:
			return "image/jpeg"
		}
	default:
		return "application/octet-stream"
	}
}

func extractPrototypeZip(dir, hash string, payload []byte, limit int64) error {
	reader, err := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		return &domain.Violation{Code: domain.CodeZipRejected, Message: "zip could not be opened"}
	}
	entries := make([]domain.ZipEntry, 0, len(reader.File))
	for _, file := range reader.File {
		size := int64(file.UncompressedSize64)
		if file.UncompressedSize64 > uint64(^uint64(0)>>1) {
			size = limit + 1
		}
		entries = append(entries, domain.ZipEntry{
			Name: file.Name, Size: size, Dir: file.FileInfo().IsDir(), Link: file.Mode()&os.ModeSymlink != 0,
		})
	}
	planned, v := domain.PlanZip(entries)
	if v != nil {
		return v
	}
	if v := domain.InspectZip(entries, limit); v != nil {
		return v
	}
	if len(planned) != len(reader.File) {
		return errors.New("zip plan does not match the archive")
	}
	dest := filepath.Join(dir, "master", hash)
	if info, err := os.Lstat(filepath.Join(dest, "index.html")); err == nil && info.Mode().IsRegular() {
		return nil
	}
	if err := os.RemoveAll(dest); err != nil {
		return err
	}
	if err := os.MkdirAll(dest, 0o750); err != nil {
		return err
	}
	var copied int64
	for i, file := range reader.File {
		plan := planned[i]
		if plan.Link {
			_ = os.RemoveAll(dest)
			return &domain.Violation{Code: domain.CodeZipRejected, Message: "zip entry is a link"}
		}
		if plan.Skip || plan.Stored == "" {
			continue
		}
		if plan.Dir || file.FileInfo().IsDir() {
			if err := os.MkdirAll(filepath.Join(dest, filepath.FromSlash(plan.Stored)), 0o750); err != nil {
				_ = os.RemoveAll(dest)
				return err
			}
			continue
		}
		target := filepath.Join(dest, filepath.FromSlash(plan.Stored))
		if !pathInside(dest, target) {
			_ = os.RemoveAll(dest)
			return &domain.Violation{Code: domain.CodeZipRejected, Message: "zip entry has an unsafe path"}
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			_ = os.RemoveAll(dest)
			return err
		}
		src, err := file.Open()
		if err != nil {
			_ = os.RemoveAll(dest)
			return err
		}
		dst, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
		if err != nil {
			_ = src.Close()
			_ = os.RemoveAll(dest)
			return err
		}
		n, copyErr := io.Copy(dst, io.LimitReader(src, limit-copied+1))
		_ = dst.Close()
		_ = src.Close()
		if copyErr != nil {
			_ = os.RemoveAll(dest)
			return copyErr
		}
		if copied > limit-n {
			_ = os.RemoveAll(dest)
			return &domain.Violation{Code: domain.CodeZipRejected, Message: "zip expands past the size limit"}
		}
		copied += n
	}
	return nil
}

func readUnder(root, rel string) ([]byte, error) {
	if strings.Contains(rel, `\`) || strings.ContainsRune(rel, 0) {
		return nil, ErrNotFound
	}
	cleaned := path.Clean("/" + rel)
	cleaned = strings.TrimPrefix(cleaned, "/")
	if cleaned == "" || cleaned == "." {
		return nil, ErrNotFound
	}
	full := filepath.Join(root, filepath.FromSlash(cleaned))
	if !pathInside(root, full) {
		return nil, ErrNotFound
	}
	info, err := os.Lstat(full)
	if err != nil || !info.Mode().IsRegular() {
		return nil, ErrNotFound
	}
	return os.ReadFile(full)
}

func pathInside(root, full string) bool {
	root = filepath.Clean(root)
	full = filepath.Clean(full)
	if full == root {
		return true
	}
	return strings.HasPrefix(full, root+string(os.PathSeparator))
}
