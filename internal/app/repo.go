package app

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"html"
	"log/slog"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"guanka/internal/domain"
	"guanka/internal/gitsync"
	"guanka/internal/lint"
	"guanka/internal/render"
	"guanka/internal/store/storedb"
)

const (
	repoReadLimit   = 8 << 20
	previewLifetime = time.Hour
)

// RepoView is the repository bound to a project. The credential and the webhook
// secret are never returned. WebhookSecret is set only on the call that created it.
type RepoView struct {
	Bound            bool      `json:"bound"`
	URL              string    `json:"url,omitempty"`
	Branch           string    `json:"branch,omitempty"`
	DocDir           string    `json:"docDir,omitempty"`
	Convention       string    `json:"convention,omitempty"`
	CredentialSet    bool      `json:"credentialSet"`
	WebhookSecretSet bool      `json:"webhookSecretSet"`
	WebhookSecret    string    `json:"webhookSecret,omitempty"`
	Webhooks         RepoHooks `json:"webhooks"`
	LastSync         *RepoSync `json:"lastSync,omitempty"`
	AllowedActions   []string  `json:"allowedActions"`
}

// RepoHooks are the three webhook addresses for this repository.
type RepoHooks struct {
	GitHub string `json:"github"`
	Gitea  string `json:"gitea"`
	GitLab string `json:"gitlab"`
}

// RepoSync is the latest fetch. OK is false when the fetch failed.
// Reason is a category (auth, not_found, network, other), never the git text.
type RepoSync struct {
	OK       bool      `json:"ok"`
	Commit   string    `json:"commit,omitempty"`
	Changed  int       `json:"changed"`
	Issues   int       `json:"issues"`
	Reason   string    `json:"reason,omitempty"`
	SyncedAt time.Time `json:"syncedAt"`
}

// RepoInput saves the binding. An empty credential on update keeps the stored one.
type RepoInput struct {
	URL           string
	Branch        string
	DocDir        string
	Convention    string
	Credential    string
	RotateWebhook bool
}

// RepoIssue is one open spec finding.
type RepoIssue struct {
	Path    string `json:"path,omitempty"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

// RepoDocItem is one indexed file.
type RepoDocItem struct {
	Path         string      `json:"path"`
	Kind         string      `json:"kind"`
	Title        string      `json:"title"`
	Requirements []string    `json:"requirements"`
	Issues       []RepoIssue `json:"issues"`
}

// RepoDocList is the repository document tree and the findings that are not on a file.
type RepoDocList struct {
	Bound      bool          `json:"bound"`
	Items      []RepoDocItem `json:"items"`
	Total      int           `json:"total"`
	Issues     []RepoIssue   `json:"issues"`
	SyncedAt   *time.Time    `json:"syncedAt,omitempty"`
	SyncOK     bool          `json:"syncOk"`
	SyncReason string        `json:"syncReason,omitempty"`
	Changed    int           `json:"changed"`
}

// RepoDoc is one repository file. HTML is sanitized Markdown. A prototype's
// source is in Body and is not HTML.
type RepoDoc struct {
	Path         string      `json:"path"`
	Kind         string      `json:"kind"`
	Title        string      `json:"title"`
	HTML         string      `json:"html"`
	Body         string      `json:"body"`
	Requirements []DocRef    `json:"requirements"`
	Issues       []RepoIssue `json:"issues"`
	PreviewURL   string      `json:"previewUrl"`
	DownloadURL  string      `json:"downloadUrl"`
}

// RepoFileBody is the raw bytes of one repository file.
type RepoFileBody struct {
	Name  string
	Media string
	Data  []byte
}

// HookTarget is what a webhook needs. Secret is the plaintext, only in memory.
type HookTarget struct {
	Branch string
	Secret string
	Status string
}

type syncTarget struct {
	ID         uuid.UUID
	ProjectID  uuid.UUID
	Code       string
	Status     string
	URL        string
	Branch     string
	DocDir     string
	Convention string
	Credential string
	Previous   string
}

// GetRepo returns the binding, or bound=false when the project has none.
func (s *Service) GetRepo(ctx context.Context, actor Actor, project string) (RepoView, error) {
	var out RepoView
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		repo, err := q.GetRepoByProject(ctx, m.Project.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			out = s.unboundRepo(m)
			return nil
		}
		if err != nil {
			return err
		}
		out, err = s.presentRepo(ctx, q, m, repo, "")
		return err
	})
	return out, err
}

// SaveRepo creates or replaces the binding. A manager does this.
func (s *Service) SaveRepo(ctx context.Context, actor Actor, project string, in RepoInput) (RepoView, error) {
	in = normalizeRepo(in)
	if err := repoValidation(domain.RepoProblems(in.URL, in.Branch, in.DocDir, in.Convention, in.Credential)); err != nil {
		return RepoView{}, err
	}
	var out RepoView
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionManage, false); err != nil {
			return err
		}
		existing, err := q.GetRepoByProject(ctx, m.Project.ID)
		missing := errors.Is(err, pgx.ErrNoRows)
		if err != nil && !missing {
			return err
		}
		credential := existing.Credential
		if in.Credential != "" || missing {
			credential, err = s.seal(in.Credential)
			if err != nil {
				return err
			}
		}
		secret := existing.WebhookSecret
		plain := ""
		if missing || in.RotateWebhook || secret == "" {
			plain, err = s.newWebhookSecret()
			if err != nil {
				return err
			}
			secret, err = s.seal(plain)
			if err != nil {
				return err
			}
		}
		var saved storedb.Repo
		if missing {
			saved, err = q.InsertRepo(ctx, storedb.InsertRepoParams{
				ProjectID: m.Project.ID, Url: in.URL, Credential: credential,
				Branch: in.Branch, DocDir: in.DocDir, Convention: in.Convention, WebhookSecret: secret,
			})
		} else {
			saved, err = q.UpdateRepo(ctx, storedb.UpdateRepoParams{
				ID: existing.ID, Url: in.URL, Credential: credential,
				Branch: in.Branch, DocDir: in.DocDir, Convention: in.Convention, WebhookSecret: secret,
			})
		}
		if err != nil {
			return err
		}
		action := "repo.updated"
		if missing {
			action = "repo.bound"
		}
		if err := s.record(ctx, q, actor, ActivityInput{
			ProjectID: &m.Project.ID, Action: action, ObjectType: "repo", ObjectID: &saved.ID, Label: m.Project.Code,
			Detail: map[string]any{"url": in.URL, "branch": in.Branch, "docDir": in.DocDir, "convention": in.Convention},
		}); err != nil {
			return err
		}
		out, err = s.presentRepo(ctx, q, m, saved, plain)
		return err
	})
	return out, err
}

// SyncRepo fetches the repository. limited is the once-a-minute MCP cap.
func (s *Service) SyncRepo(ctx context.Context, actor Actor, project string, limited bool) (RepoSync, error) {
	var id uuid.UUID
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := permitSync(m); err != nil {
			return err
		}
		repo, err := q.GetRepoByProject(ctx, m.Project.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return &domain.Violation{Code: domain.CodeRepoNotBound, Message: "bind a repository before syncing"}
		}
		if err != nil {
			return err
		}
		id = repo.ID
		return nil
	})
	if err != nil {
		return RepoSync{}, err
	}
	if limited && !s.syncLimit.allow(id.String()) {
		return RepoSync{}, ErrRateLimited
	}
	return s.syncRepo(ctx, actor, id)
}

// SyncAllRepos is the five-minute fallback. A paused project is left alone.
// One failure does not stop the others.
func (s *Service) SyncAllRepos(ctx context.Context) error {
	var rows []storedb.ListRepoJobsRow
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		var err error
		rows, err = q.ListRepoJobs(ctx)
		return err
	})
	if err != nil {
		return err
	}
	for _, row := range rows {
		if domain.ProjectAcceptsWrite(row.ProjectStatus) != nil {
			continue
		}
		if _, err := s.syncRepo(ctx, System(SourceJob), row.ID); err != nil {
			slog.Default().Error("repo sync job", "repo", row.ID.String(), "error", err.Error())
		}
	}
	return nil
}

// HookTarget loads the webhook secret. A missing repository is ErrNotFound.
func (s *Service) HookTarget(ctx context.Context, id uuid.UUID) (HookTarget, error) {
	var out HookTarget
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		row, err := q.GetRepoByID(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		secret, err := s.openSeal(row.WebhookSecret)
		if err != nil {
			return ErrInvalidSignature
		}
		out = HookTarget{Branch: row.Branch, Secret: secret, Status: row.ProjectStatus}
		return nil
	})
	return out, err
}

// SyncWebhook fetches after the signature has been checked.
func (s *Service) SyncWebhook(ctx context.Context, id uuid.UUID) (RepoSync, error) {
	return s.syncRepo(ctx, System(SourceWebhook), id)
}

// ListRepoDocs returns the indexed files and open findings.
func (s *Service) ListRepoDocs(ctx context.Context, actor Actor, project string) (RepoDocList, error) {
	var out RepoDocList
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, err := s.enter(ctx, q, actor, project)
		if err != nil {
			return err
		}
		if err := m.can(domain.ActionView, false); err != nil {
			return err
		}
		repo, err := q.GetRepoByProject(ctx, m.Project.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			out = RepoDocList{Bound: false, Items: []RepoDocItem{}, Issues: []RepoIssue{}}
			return nil
		}
		if err != nil {
			return err
		}
		out, err = s.repoDocs(ctx, q, m.Project.ID, repo.ID)
		return err
	})
	if out.Items == nil {
		out.Items = []RepoDocItem{}
	}
	if out.Issues == nil {
		out.Issues = []RepoIssue{}
	}
	return out, err
}

// GetRepoDoc returns one indexed file. Markdown is sanitized. Secret-like files are refused.
func (s *Service) GetRepoDoc(ctx context.Context, actor Actor, project, rawPath string) (RepoDoc, error) {
	var out RepoDoc
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		m, repo, rel, err := s.repoFile(ctx, q, actor, project, rawPath)
		if err != nil {
			return err
		}
		if domain.SecretPath(rel) {
			return forbid("move this certificate or password file into the project credentials")
		}
		row, err := q.GetArtifact(ctx, storedb.GetArtifactParams{RepoID: repo.ID, Path: rel})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		issues, err := q.ListOpenLint(ctx, repo.ID)
		if err != nil {
			return err
		}
		refs, err := s.docRefs(ctx, q, m.Project.ID, domain.SplitCodes(row.RequirementCode))
		if err != nil {
			return err
		}
		body, htmlBody, err := s.readRepoText(repo, m.Project.Code, rel, row.Kind)
		if err != nil {
			return err
		}
		out = RepoDoc{
			Path: rel, Kind: row.Kind, Title: row.Title, HTML: htmlBody, Body: body,
			Requirements: refs, Issues: issuesFor(issues, rel, false),
			PreviewURL:  s.previewURL(row.Kind, m.Project.Code, rel),
			DownloadURL: repoDownload(m.Project.Code, rel),
		}
		return nil
	})
	if out.Requirements == nil {
		out.Requirements = []DocRef{}
	}
	if out.Issues == nil {
		out.Issues = []RepoIssue{}
	}
	return out, err
}

// GetReadableDoc returns an online document, or a repository document when the
// online path does not exist.
func (s *Service) GetReadableDoc(ctx context.Context, actor Actor, project, docPath string) (Doc, error) {
	doc, err := s.GetDocByPath(ctx, actor, project, docPath)
	if err == nil {
		return doc, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return Doc{}, err
	}
	file, err := s.GetRepoDoc(ctx, actor, project, docPath)
	if err != nil {
		var violation *domain.Violation
		if errors.As(err, &violation) && violation.Code == domain.CodeRepoNotBound {
			return Doc{}, ErrNotFound
		}
		return Doc{}, err
	}
	return Doc{Path: file.Path, Title: file.Title, Body: file.Body, Requirements: file.Requirements}, nil
}

// OpenRepoFile returns bytes for a download. Secret-like files are refused.
func (s *Service) OpenRepoFile(ctx context.Context, actor Actor, project, rawPath string) (RepoFileBody, error) {
	var out RepoFileBody
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		_, repo, rel, err := s.repoFile(ctx, q, actor, project, rawPath)
		if err != nil {
			return err
		}
		if domain.SecretPath(rel) {
			return forbid("move this certificate or password file into the project credentials")
		}
		if _, err := q.GetArtifact(ctx, storedb.GetArtifactParams{RepoID: repo.ID, Path: rel}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		data, err := readMirror(s.files.Dir, repo.ID, repo.DocDir, rel)
		if err != nil {
			return err
		}
		out = RepoFileBody{Name: path.Base(rel), Media: downloadMedia(rel), Data: data}
		return nil
	})
	return out, err
}

// OpenPrototype returns one file from the prototype directory. The caller has
// already checked the preview token.
func (s *Service) OpenPrototype(ctx context.Context, project, rawPath string) ([]byte, error) {
	if rel, ok := strings.CutPrefix(rawPath, "m/"); ok {
		return s.OpenMasterPreview(ctx, project, rel)
	}
	var repo storedb.Repo
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		row, err := q.GetProjectByCode(ctx, project)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		repo, err = q.GetRepoByProject(ctx, row.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	rel, err := cleanRepoPath(repo.DocDir, rawPath)
	if err != nil {
		return nil, err
	}
	kind, ok := domain.FolderKind(repo.Convention, rel)
	if !ok || kind != "prototype" || domain.SecretPath(rel) {
		return nil, ErrNotFound
	}
	data, err := readMirror(s.files.Dir, repo.ID, repo.DocDir, rel)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, gitsync.ErrEscape) || errors.Is(err, gitsync.ErrSecret) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return data, nil
}

// PreviewURL is the sandboxed address of a prototype file. It is empty when
// preview is not configured or the file is not a prototype.
func (s *Service) PreviewURL(kind, project, rel string) string {
	return s.previewURL(kind, project, rel)
}

func (s *Service) attachRepoLint(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, out *Board) error {
	_, err := q.GetRepoByProject(ctx, projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		out.RepoBound = false
		out.LintOpen = 0
		return nil
	}
	if err != nil {
		return err
	}
	n, err := q.CountOpenLintByProject(ctx, projectID)
	if err != nil {
		return err
	}
	out.RepoBound = true
	out.LintOpen = int(n)
	return nil
}

func (s *Service) syncRepo(ctx context.Context, actor Actor, id uuid.UUID) (RepoSync, error) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	target, err := s.loadSyncTarget(ctx, id)
	if err != nil {
		return RepoSync{}, err
	}
	if err := domain.ProjectAcceptsWrite(target.Status); err != nil {
		return RepoSync{}, err
	}
	result, fetchErr := s.fetchRepo(ctx, target)
	if fetchErr != nil {
		s.failSync(ctx, actor, target, fetchErr)
		return RepoSync{}, syncError(fetchErr, target.Credential)
	}
	files, err := lint.Scan(result.Dir, target.DocDir, lint.DefaultLimits())
	if err != nil {
		s.failSync(ctx, actor, target, err)
		return RepoSync{}, syncError(err, target.Credential)
	}
	return s.indexRepo(ctx, actor, target, result, files)
}

func (s *Service) loadSyncTarget(ctx context.Context, id uuid.UUID) (syncTarget, error) {
	var out syncTarget
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		row, err := q.GetRepoByID(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return &domain.Violation{Code: domain.CodeRepoNotBound, Message: "bind a repository before syncing"}
		}
		if err != nil {
			return err
		}
		credential, err := s.openSeal(row.Credential)
		if err != nil {
			return &SyncFailedError{Reason: "other"}
		}
		out = syncTarget{
			ID: row.ID, ProjectID: row.ProjectID, Code: row.ProjectCode, Status: row.ProjectStatus,
			URL: row.Url, Branch: row.Branch, DocDir: row.DocDir, Convention: row.Convention,
			Credential: credential, Previous: row.LastCommit,
		}
		return nil
	})
	return out, err
}

func (s *Service) fetchRepo(ctx context.Context, target syncTarget) (gitsync.Result, error) {
	if strings.TrimSpace(s.files.Dir) == "" {
		return gitsync.Result{}, errors.New("data directory is not configured")
	}
	req := gitsync.Request{
		URL: target.URL, Branch: target.Branch, Credential: target.Credential,
		Dir: filepath.Join(s.files.Dir, "mirrors", target.ID.String()), Previous: target.Previous,
	}
	if s.repoFetcher != nil {
		return s.repoFetcher(ctx, req)
	}
	return gitsync.Fetch(ctx, req)
}

func (s *Service) indexRepo(ctx context.Context, actor Actor, target syncTarget, result gitsync.Result, files []domain.RepoFile) (RepoSync, error) {
	var out RepoSync
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		codes, err := q.ListRequirementCodes(ctx, target.ProjectID)
		if err != nil {
			return err
		}
		issues := lint.Check(target.Convention, files, codes)
		if err := s.replaceArtifacts(ctx, q, target, result, files); err != nil {
			return err
		}
		if err := s.reconcileLint(ctx, q, target.ID, issues); err != nil {
			return err
		}
		if err := q.UpdateRepoCommit(ctx, storedb.UpdateRepoCommitParams{ID: target.ID, LastCommit: result.Commit}); err != nil {
			return err
		}
		out = RepoSync{OK: true, Commit: result.Commit, Changed: result.Changed, Issues: len(issues), SyncedAt: s.now()}
		return s.recordSync(ctx, q, actor, target, out)
	})
	if err != nil {
		s.failSync(ctx, actor, target, err)
		return RepoSync{}, err
	}
	return out, nil
}

func (s *Service) replaceArtifacts(ctx context.Context, q *storedb.Queries, target syncTarget, result gitsync.Result, files []domain.RepoFile) error {
	existing, err := q.ListArtifacts(ctx, target.ID)
	if err != nil {
		return err
	}
	keep := map[string]struct{}{}
	var when *time.Time
	if !result.When.IsZero() {
		at := result.When
		when = &at
	}
	author := clip(result.Author, 200)
	for _, file := range files {
		keep[file.Path] = struct{}{}
		title := clip(domain.TitleFromMarkdown(file.Path, file.Body), 200)
		if err := q.UpsertArtifact(ctx, storedb.UpsertArtifactParams{
			RepoID: target.ID, Path: file.Path, Kind: domain.Classify(target.Convention, file.Path),
			Title: title, RequirementCode: domain.JoinCodes(domain.RequirementCodes(path.Base(file.Path), file.Body)),
			BlobID: blobOf(result.Blobs, target.DocDir, file.Path), CommitID: result.Commit, Author: author, CommittedAt: when,
		}); err != nil {
			return err
		}
	}
	for _, row := range existing {
		if _, ok := keep[row.Path]; ok {
			continue
		}
		if err := q.DeleteArtifact(ctx, storedb.DeleteArtifactParams{RepoID: target.ID, Path: row.Path}); err != nil {
			return err
		}
	}
	return nil
}

// blobOf looks up the git object id. Paths in the index are relative to the
// document directory; ls-files paths are relative to the repository root.
// A missing map, or a directory entry git does not list, returns "" so the
// upsert still records this sync's commit.
func blobOf(blobs map[string]string, docDir, rel string) string {
	if len(blobs) == 0 {
		return ""
	}
	rel = strings.TrimPrefix(filepath.ToSlash(rel), "/")
	dir := strings.Trim(filepath.ToSlash(strings.TrimSpace(docDir)), "/")
	key := rel
	if dir != "" && dir != "." {
		key = dir + "/" + rel
	}
	return blobs[key]
}

func (s *Service) reconcileLint(ctx context.Context, q *storedb.Queries, repoID uuid.UUID, issues []domain.LintIssue) error {
	open, err := q.ListOpenLint(ctx, repoID)
	if err != nil {
		return err
	}
	openKey := map[string]struct{}{}
	for _, row := range open {
		openKey[row.Path+"\x00"+row.Rule] = struct{}{}
	}
	fresh := map[string]domain.LintIssue{}
	for _, issue := range issues {
		fresh[issue.Path+"\x00"+issue.Rule] = issue
	}
	now := s.now()
	for key, issue := range fresh {
		if _, ok := openKey[key]; ok {
			continue
		}
		if err := q.InsertLint(ctx, storedb.InsertLintParams{
			RepoID: repoID, Path: issue.Path, Rule: issue.Rule, Message: issue.Message, FoundAt: now,
		}); err != nil {
			return err
		}
	}
	for _, row := range open {
		if _, ok := fresh[row.Path+"\x00"+row.Rule]; ok {
			continue
		}
		at := now
		if err := q.ResolveLint(ctx, storedb.ResolveLintParams{RepoID: repoID, Path: row.Path, Rule: row.Rule, ResolvedAt: &at}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) failSync(ctx context.Context, actor Actor, target syncTarget, cause error) {
	scrubbed := gitsync.Scrub(cause.Error(), target.Credential)
	slog.Default().Error("repo sync", "project", target.Code, "error", scrubbed)
	err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		return s.recordSync(ctx, q, actor, target, RepoSync{OK: false, Reason: gitsync.FailureReason(scrubbed), SyncedAt: s.now()})
	})
	if err != nil {
		slog.Default().Error("repo sync activity", "project", target.Code, "error", err.Error())
	}
}

func (s *Service) recordSync(ctx context.Context, q *storedb.Queries, actor Actor, target syncTarget, sync RepoSync) error {
	detail := map[string]any{"ok": sync.OK, "commit": sync.Commit, "changed": sync.Changed, "issues": sync.Issues}
	if !sync.OK && sync.Reason != "" {
		detail["reason"] = sync.Reason
	}
	return s.record(ctx, q, actor, ActivityInput{
		ProjectID: &target.ProjectID, Action: "repo.synced", ObjectType: "repo", ObjectID: &target.ID, Label: target.Code,
		Detail: detail,
	})
}

func (s *Service) repoDocs(ctx context.Context, q *storedb.Queries, projectID, repoID uuid.UUID) (RepoDocList, error) {
	rows, err := q.ListArtifacts(ctx, repoID)
	if err != nil {
		return RepoDocList{}, err
	}
	open, err := q.ListOpenLint(ctx, repoID)
	if err != nil {
		return RepoDocList{}, err
	}
	paths := map[string]struct{}{}
	items := make([]RepoDocItem, 0, len(rows))
	for _, row := range rows {
		paths[row.Path] = struct{}{}
		items = append(items, RepoDocItem{
			Path: row.Path, Kind: row.Kind, Title: row.Title,
			Requirements: domain.SplitCodes(row.RequirementCode), Issues: issuesFor(open, row.Path, false),
		})
	}
	extra := []RepoIssue{}
	for _, issue := range open {
		if _, ok := paths[issue.Path]; ok {
			continue
		}
		extra = append(extra, RepoIssue{Path: issue.Path, Rule: issue.Rule, Message: issue.Message})
	}
	out := RepoDocList{Bound: true, Items: items, Total: len(items), Issues: extra}
	last, err := s.lastSync(ctx, q, projectID)
	if err != nil {
		return RepoDocList{}, err
	}
	if last != nil {
		out.SyncedAt = &last.SyncedAt
		out.SyncOK = last.OK
		out.SyncReason = last.Reason
		out.Changed = last.Changed
	}
	return out, nil
}

func (s *Service) repoFile(ctx context.Context, q *storedb.Queries, actor Actor, project, rawPath string) (membership, storedb.Repo, string, error) {
	m, err := s.enter(ctx, q, actor, project)
	if err != nil {
		return membership{}, storedb.Repo{}, "", err
	}
	if err := m.can(domain.ActionView, false); err != nil {
		return membership{}, storedb.Repo{}, "", err
	}
	repo, err := q.GetRepoByProject(ctx, m.Project.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return membership{}, storedb.Repo{}, "", &domain.Violation{Code: domain.CodeRepoNotBound, Message: "bind a repository before syncing"}
	}
	if err != nil {
		return membership{}, storedb.Repo{}, "", err
	}
	rel, err := cleanRepoPath(repo.DocDir, rawPath)
	if err != nil {
		return membership{}, storedb.Repo{}, "", err
	}
	return m, repo, rel, nil
}

func (s *Service) readRepoText(repo storedb.Repo, project, rel, kind string) (string, string, error) {
	if !textExt(rel) {
		return "", "", nil
	}
	data, err := readMirror(s.files.Dir, repo.ID, repo.DocDir, rel)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", "", ErrNotFound
		}
		return "", "", err
	}
	body := string(data)
	if kind == "prototype" || (path.Ext(rel) != ".md" && path.Ext(rel) != ".markdown") {
		return body, "", nil
	}
	rendered, err := render.HTML(body)
	if err != nil {
		return "", "", err
	}
	return body, rewriteRepoImages(rendered, project, rel), nil
}

func (s *Service) docRefs(ctx context.Context, q *storedb.Queries, projectID uuid.UUID, codes []string) ([]DocRef, error) {
	if len(codes) == 0 {
		return []DocRef{}, nil
	}
	rows, err := q.RequirementsByCodes(ctx, storedb.RequirementsByCodesParams{ProjectID: projectID, Codes: codes})
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, row := range rows {
		names[row.Code] = row.Name
	}
	out := make([]DocRef, 0, len(codes))
	for _, code := range codes {
		out = append(out, DocRef{Code: code, Name: names[code]})
	}
	return out, nil
}

func (s *Service) presentRepo(ctx context.Context, q *storedb.Queries, m membership, repo storedb.Repo, secret string) (RepoView, error) {
	last, err := s.lastSync(ctx, q, m.Project.ID)
	if err != nil {
		return RepoView{}, err
	}
	return RepoView{
		Bound: true, URL: repo.Url, Branch: repo.Branch, DocDir: repo.DocDir, Convention: repo.Convention,
		CredentialSet: repo.Credential != "", WebhookSecretSet: repo.WebhookSecret != "", WebhookSecret: secret,
		Webhooks: s.hooks(repo.ID), LastSync: last, AllowedActions: repoActions(m),
	}, nil
}

func (s *Service) unboundRepo(m membership) RepoView {
	return RepoView{Bound: false, Webhooks: RepoHooks{}, AllowedActions: repoActions(m)}
}

func (s *Service) lastSync(ctx context.Context, q *storedb.Queries, projectID uuid.UUID) (*RepoSync, error) {
	id := projectID
	row, err := q.LatestRepoSync(ctx, &id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return repoSyncFromDetail(row.CreatedAt, row.Detail), nil
}

// lastSuccessfulSync is the latest repo.synced row with ok true. Reviews compare
// file status with this time. The repository page still uses lastSync, which
// includes a failure.
func (s *Service) lastSuccessfulSync(ctx context.Context, q *storedb.Queries, projectID uuid.UUID) (*RepoSync, error) {
	id := projectID
	row, err := q.LatestSuccessfulRepoSync(ctx, &id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return repoSyncFromDetail(row.CreatedAt, row.Detail), nil
}

func repoSyncFromDetail(at time.Time, raw []byte) *RepoSync {
	var detail struct {
		OK      bool   `json:"ok"`
		Commit  string `json:"commit"`
		Changed int    `json:"changed"`
		Issues  int    `json:"issues"`
		Reason  string `json:"reason"`
	}
	_ = json.Unmarshal(raw, &detail)
	return &RepoSync{OK: detail.OK, Commit: detail.Commit, Changed: detail.Changed, Issues: detail.Issues, Reason: detail.Reason, SyncedAt: at}
}

func (s *Service) hooks(id uuid.UUID) RepoHooks {
	return RepoHooks{GitHub: s.hookURL("github", id), Gitea: s.hookURL("gitea", id), GitLab: s.hookURL("gitlab", id)}
}

func (s *Service) hookURL(provider string, id uuid.UUID) string {
	path := "/hooks/" + provider + "/" + id.String()
	if s.publicURL == "" {
		return path
	}
	return s.publicURL + path
}

func (s *Service) previewURL(kind, project, rel string) string {
	if kind != "prototype" || s.prototypeURL == "" || s.appSecret == "" {
		return ""
	}
	payload := project + "|" + strconv.FormatInt(s.now().Add(previewLifetime).Unix(), 10)
	mac := hmac.New(sha256.New, []byte(s.appSecret))
	_, _ = mac.Write([]byte(payload))
	token := base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	var b strings.Builder
	b.WriteString(s.prototypeURL)
	b.WriteString("/p/")
	b.WriteString(token)
	for _, part := range strings.Split(rel, "/") {
		b.WriteByte('/')
		b.WriteString(url.PathEscape(part))
	}
	return b.String()
}

func (s *Service) seal(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	if s.box == nil {
		return "", errors.New("secret box is not configured")
	}
	return s.box.Encrypt(plain)
}

func (s *Service) openSeal(stored string) (string, error) {
	if stored == "" {
		return "", nil
	}
	if s.box == nil {
		return "", errors.New("secret box is not configured")
	}
	return s.box.Decrypt(stored)
}

func (s *Service) newWebhookSecret() (string, error) {
	token, _, err := newSecret()
	return token, err
}

func permitSync(m membership) error {
	allowed := m.Global == domain.GlobalAdmin
	if !allowed && m.Member.ID != uuid.Nil && domain.CanSyncRepo(m.Role) == nil {
		allowed = true
	}
	if !allowed {
		return forbid("a guest cannot sync the repository")
	}
	if v := domain.ProjectAcceptsWrite(m.Project.Status); v != nil {
		return v
	}
	return nil
}

func repoActions(m membership) []string {
	var out []string
	if m.can(domain.ActionManage, false) == nil {
		out = append(out, "edit")
	}
	if permitSync(m) == nil {
		out = append(out, "sync")
	}
	return m.shown(listOf(out))
}

func normalizeRepo(in RepoInput) RepoInput {
	in.URL = trim(in.URL)
	in.Branch = trim(in.Branch)
	in.DocDir = trim(in.DocDir)
	in.Convention = trim(in.Convention)
	if in.Branch == "" {
		in.Branch = "main"
	}
	if in.DocDir == "" || in.DocDir == "." {
		in.DocDir = "docs"
	}
	return in
}

func repoValidation(problems map[string]string) error {
	if len(problems) == 0 {
		return nil
	}
	keys := make([]string, 0, len(problems))
	for key := range problems {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	fields := make([]FieldError, 0, len(keys))
	for _, key := range keys {
		fields = append(fields, FieldError{Location: key, Message: problems[key]})
	}
	return &ValidationError{Fields: fields}
}

func cleanRepoPath(docDir, raw string) (string, error) {
	cleaned, ok := domain.SafeRel(raw)
	if !ok {
		return "", invalid("query.path", "that path leaves the repository")
	}
	docDir = strings.Trim(strings.TrimSpace(docDir), "/")
	if docDir != "" && docDir != "." {
		prefix := docDir + "/"
		if cleaned == docDir {
			return "", invalid("query.path", "that path leaves the repository")
		}
		cleaned = strings.TrimPrefix(cleaned, prefix)
	}
	if _, ok := domain.SafeRel(cleaned); !ok {
		return "", invalid("query.path", "that path leaves the repository")
	}
	return cleaned, nil
}

func readMirror(dataDir string, repoID uuid.UUID, docDir, rel string) ([]byte, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, os.ErrNotExist
	}
	data, err := gitsync.Read(filepath.Join(dataDir, "mirrors", repoID.String()), docDir, rel, repoReadLimit)
	if errors.Is(err, gitsync.ErrEscape) {
		return nil, invalid("query.path", "that path leaves the repository")
	}
	if errors.Is(err, gitsync.ErrSecret) {
		return nil, forbid("move this certificate or password file into the project credentials")
	}
	if errors.Is(err, gitsync.ErrTooLarge) {
		return nil, ErrTooLarge
	}
	return data, err
}

func issuesFor(rows []storedb.ListOpenLintRow, path string, includePath bool) []RepoIssue {
	out := []RepoIssue{}
	for _, row := range rows {
		if row.Path != path {
			continue
		}
		item := RepoIssue{Rule: row.Rule, Message: row.Message}
		if includePath {
			item.Path = row.Path
		}
		out = append(out, item)
	}
	return out
}

func repoDownload(project, rel string) string {
	return "/api/projects/" + url.PathEscape(project) + "/repo-docs/raw?path=" + url.QueryEscape(rel)
}

var srcAttr = regexp.MustCompile(`(?i)(\bsrc=")([^"]*)(")`)

func rewriteRepoImages(source, project, filePath string) string {
	dir := path.Dir(filePath)
	if dir == "." {
		dir = ""
	}
	return srcAttr.ReplaceAllStringFunc(source, func(match string) string {
		parts := srcAttr.FindStringSubmatch(match)
		if len(parts) != 4 {
			return match
		}
		target := strings.TrimSpace(parts[2])
		lower := strings.ToLower(target)
		if target == "" || strings.HasPrefix(target, "#") || strings.HasPrefix(target, "/") || strings.HasPrefix(lower, "data:") || strings.Contains(lower, "://") {
			return match
		}
		joined := target
		if dir != "" {
			joined = dir + "/" + target
		}
		cleaned, ok := domain.SafeRel(joined)
		if !ok {
			return match
		}
		next := repoDownload(project, cleaned)
		return parts[1] + html.EscapeString(next) + parts[3]
	})
}

func downloadMedia(rel string) string {
	switch strings.ToLower(path.Ext(rel)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".md", ".markdown", ".txt":
		return "text/plain; charset=utf-8"
	default:
		return "application/octet-stream"
	}
}

func textExt(rel string) bool {
	switch strings.ToLower(path.Ext(rel)) {
	case ".md", ".markdown", ".txt", ".html", ".htm":
		return true
	default:
		return false
	}
}

func syncError(err error, credential string) error {
	if errors.Is(err, lint.ErrTooLarge) || errors.Is(err, gitsync.ErrTooLarge) || errors.Is(err, ErrTooLarge) {
		return ErrTooLarge
	}
	var failed *SyncFailedError
	if errors.As(err, &failed) {
		return failed
	}
	if errors.Is(err, ErrSyncFailed) {
		return &SyncFailedError{Reason: "other"}
	}
	return &SyncFailedError{Reason: gitsync.FailureReason(gitsync.Scrub(err.Error(), credential))}
}

func clip(value string, n int) string {
	if utf8.RuneCountInString(value) <= n {
		return value
	}
	return string([]rune(value)[:n])
}
