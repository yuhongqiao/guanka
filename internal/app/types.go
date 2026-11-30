package app

import (
	"time"

	"github.com/google/uuid"
)

// User is a person who can sign in. Password hashes never leave the service.
type User struct {
	ID                 uuid.UUID  `json:"id"`
	Email              string     `json:"email"`
	Name               string     `json:"name"`
	IsAdmin            bool       `json:"isAdmin"`
	Status             string     `json:"status"`
	GlobalRole         string     `json:"globalRole,omitempty"`
	JobTitle           string     `json:"jobTitle,omitempty"`
	Phone              string     `json:"phone,omitempty"`
	DepartmentID       *uuid.UUID `json:"departmentId,omitempty"`
	DepartmentName     string     `json:"departmentName,omitempty"`
	EmailNotify        bool       `json:"emailNotify"`
	MustChangePassword bool       `json:"mustChangePassword"`
	Locked             bool       `json:"locked"`
	LastLoginAt        *time.Time `json:"lastLoginAt,omitempty"`
}

// LoginResult is a new session. Token is the raw cookie value, shown once.
type LoginResult struct {
	Token     string
	ExpiresAt time.Time
	User      User
}

// Project is one project the caller belongs to.
// OwnerName is the person responsible for the project.
// CurrentPhase is the current gate of the default open version, the same value as the board.
// It is empty when the project has no open version, or every gate has passed or been skipped.
type Project struct {
	ID           uuid.UUID `json:"id"`
	Code         string    `json:"code"`
	Name         string    `json:"name"`
	MyRole       string    `json:"myRole,omitempty"`
	OwnerName    string    `json:"ownerName"`
	CurrentPhase string    `json:"currentPhase"`
}

// Member is a person or an AI on a project.
type Member struct {
	ID         uuid.UUID  `json:"id"`
	Kind       string     `json:"kind"`
	Role       string     `json:"role"`
	Status     string     `json:"status"`
	Name       string     `json:"name"`
	Email      string     `json:"email,omitempty"`
	OwnerName  string     `json:"ownerName,omitempty"`
	UserID     *uuid.UUID `json:"userId,omitempty"`
	AgentID    *uuid.UUID `json:"agentId,omitempty"`
	AgentKind  string     `json:"agentKind,omitempty"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
}

// PhaseConfig is one phase's approvers and gate criteria.
type PhaseConfig struct {
	Phase     string   `json:"phase"`
	PassRule  string   `json:"passRule"`
	Criteria  []string `json:"criteria"`
	Approvers []Member `json:"approvers"`
}

// Version is a release slice of a project.
type Version struct {
	ID     uuid.UUID   `json:"id"`
	Code   string      `json:"code"`
	Scope  string      `json:"scope"`
	Status string      `json:"status"`
	Phases []PhasePlan `json:"phases"`
}

// PhasePlan is one phase's planned date on a version. Date is YYYY-MM-DD or empty.
type PhasePlan struct {
	Phase     string `json:"phase"`
	PlannedOn string `json:"plannedOn"`
}

// Requirement is the detail the requirement page reads.
type Requirement struct {
	ID           uuid.UUID               `json:"id"`
	Code         string                  `json:"code"`
	Name         string                  `json:"name"`
	Priority     string                  `json:"priority"`
	DocPath      string                  `json:"docPath"`
	OwnerID      *uuid.UUID              `json:"ownerId,omitempty"`
	Version      string                  `json:"version"`
	Phases       []PhaseState            `json:"phases"`
	Body         string                  `json:"body"`
	BodyHTML     string                  `json:"bodyHtml"`
	Acceptance   string                  `json:"acceptance"`
	SortOrder    int                     `json:"sortOrder"`
	StoryPoints  *float64                `json:"storyPoints,omitempty"`
	Source       string                  `json:"source"`
	RaisedBy     string                  `json:"raisedBy"`
	ConfirmedBy  string                  `json:"confirmedBy"`
	ConfirmVia   string                  `json:"confirmVia"`
	ConfirmedAt  string                  `json:"confirmedAt,omitempty"`
	Related      string                  `json:"related,omitempty"`
	Relation     string                  `json:"relation,omitempty"`
	CurrentPhase string                  `json:"currentPhase"`
	BodyLocked   bool                    `json:"bodyLocked"`
	TaskCount    int                     `json:"taskCount"`
	CreatedAt    string                  `json:"createdAt"`
	UpdatedAt    string                  `json:"updatedAt"`
	Children     []RequirementLink       `json:"children"`
	Revisions    []RequirementRevision   `json:"revisions"`
	Dependencies []DependencyRef         `json:"dependencies,omitempty"`
	Deployments  []RequirementDeployment `json:"deployments,omitempty"`
}

// RequirementLink is a supplement or a change of this requirement.
type RequirementLink struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Relation string `json:"relation"`
}

// RequirementRevision is one earlier copy of the body and acceptance criteria.
type RequirementRevision struct {
	Body       string    `json:"body"`
	Acceptance string    `json:"acceptance"`
	At         time.Time `json:"at"`
}

// PhaseState is one phase of one requirement, including what the caller may do.
type PhaseState struct {
	Phase          string   `json:"phase"`
	Status         string   `json:"status"`
	RowVersion     int      `json:"rowVersion"`
	BlockerID      string   `json:"blockerId,omitempty"`
	BlockerSummary string   `json:"blockerSummary,omitempty"`
	ReviewID       string   `json:"reviewId,omitempty"`
	AllowedActions []string `json:"allowedActions"`
}

// Task is one unit of work.
type Task struct {
	ID             uuid.UUID `json:"id"`
	Code           string    `json:"code"`
	Ref            string    `json:"ref"`
	Name           string    `json:"name"`
	Phase          string    `json:"phase"`
	Status         string    `json:"status"`
	DoneWhen       string    `json:"doneWhen"`
	Evidence       string    `json:"evidence,omitempty"`
	RowVersion     int       `json:"rowVersion"`
	Requirement    string    `json:"requirement,omitempty"`
	Version        string    `json:"version"`
	AssigneeKind   string    `json:"assigneeKind,omitempty"`
	AssigneeName   string    `json:"assigneeName,omitempty"`
	AssigneeID     string    `json:"assigneeId,omitempty"`
	Priority       int       `json:"priority"`
	DueOn          string    `json:"dueOn,omitempty"`
	EstimateHours  *float64  `json:"estimateHours,omitempty"`
	SpentHours     *float64  `json:"spentHours,omitempty"`
	RemainingHours *float64  `json:"remainingHours,omitempty"`
	Overdue        bool      `json:"overdue"`
	Sprint         string    `json:"sprint,omitempty"`
	AllowedActions []string  `json:"allowedActions"`
}

// Effort is one time entry on a task.
type Effort struct {
	ID             uuid.UUID `json:"id"`
	ActorKind      string    `json:"actorKind"`
	ActorName      string    `json:"actorName"`
	SpentOn        string    `json:"spentOn"`
	Hours          float64   `json:"hours"`
	RemainingHours *float64  `json:"remainingHours,omitempty"`
	Note           string    `json:"note"`
}

// TaskImportLine is one row of a task import, before or after it is written.
type TaskImportLine struct {
	Line        int    `json:"line"`
	OK          bool   `json:"ok"`
	Reason      string `json:"reason,omitempty"`
	Requirement string `json:"requirement"`
	Phase       string `json:"phase"`
	Name        string `json:"name"`
	DoneWhen    string `json:"doneWhen"`
	Assignee    string `json:"assignee"`
	Estimate    string `json:"estimate"`
	Due         string `json:"due"`
}

// TaskImport is a preview or the tasks a confirmed import created.
type TaskImport struct {
	Lines []TaskImportLine `json:"lines"`
	Tasks []Task           `json:"tasks"`
}

// Review is a phase review and its ballots.
type Review struct {
	ID                    uuid.UUID     `json:"id"`
	Version               string        `json:"version"`
	Phase                 string        `json:"phase"`
	Status                string        `json:"status"`
	SelfCheck             string        `json:"selfCheck"`
	Issues                string        `json:"issues,omitempty"`
	Deadline              string        `json:"deadline,omitempty"`
	ApplicantName         string        `json:"applicantName"`
	ApplicantKind         string        `json:"applicantKind"`
	OwnerName             string        `json:"ownerName,omitempty"`
	Items                 []ReviewItem  `json:"items"`
	Approvers             []Ballot      `json:"approvers"`
	Criteria              []string      `json:"criteria"`
	Testing               []TestingFact `json:"testing"`
	ProductionDeployments []Deployment  `json:"productionDeployments,omitempty"`
	AllowedActions        []string      `json:"allowedActions"`
	CreatedAt             time.Time     `json:"createdAt"`
}

// ReviewItem is one requirement covered by a review, with the links typed at request time.
type ReviewItem struct {
	Requirement string   `json:"requirement"`
	Name        string   `json:"name"`
	Links       []string `json:"links"`
}

// Ballot is one current approver's vote, or a pending seat.
type Ballot struct {
	UserID     uuid.UUID `json:"userId"`
	Name       string    `json:"name"`
	Conclusion string    `json:"conclusion"`
	Comment    string    `json:"comment,omitempty"`
	Issues     string    `json:"issues,omitempty"`
	Deadline   string    `json:"deadline,omitempty"`
	Checks     []Check   `json:"checks"`
}

// Check is one gate criterion judged on a ballot. Result is pass, fail or na.
type Check struct {
	Text   string `json:"text"`
	Result string `json:"result"`
}

// Blocker is something a requirement is waiting on.
type Blocker struct {
	ID           uuid.UUID  `json:"id"`
	Summary      string     `json:"summary"`
	WaitingOn    string     `json:"waitingOn"`
	StartedOn    string     `json:"startedOn"`
	Status       string     `json:"status"`
	Requirements []string   `json:"requirements"`
	DependencyID *uuid.UUID `json:"dependencyId,omitempty"`
}

// Decision is an appended project decision.
type Decision struct {
	ID        uuid.UUID `json:"id"`
	Summary   string    `json:"summary"`
	Reason    string    `json:"reason"`
	Impact    string    `json:"impact"`
	DecidedBy string    `json:"decidedBy"`
	DecidedOn string    `json:"decidedOn"`
}

// Comment is a note on a requirement, task or review.
type Comment struct {
	ID         uuid.UUID `json:"id"`
	Body       string    `json:"body"`
	AuthorKind string    `json:"authorKind"`
	AuthorName string    `json:"authorName"`
	OwnerName  string    `json:"ownerName,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
}

// Activity is one recorded action.
type Activity struct {
	ID         uuid.UUID `json:"id"`
	Action     string    `json:"action"`
	Label      string    `json:"label"`
	ActorKind  string    `json:"actorKind"`
	ActorName  string    `json:"actorName"`
	OwnerName  string    `json:"ownerName,omitempty"`
	ObjectType string    `json:"objectType"`
	ObjectID   string    `json:"objectId,omitempty"`
	Project    string    `json:"project,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
}

// AIAgent is an AI member. The token is not included.
type AIAgent struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	Kind       string     `json:"kind"`
	Role       string     `json:"role"`
	Enabled    bool       `json:"enabled"`
	OwnerName  string     `json:"ownerName"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
	MemberID   uuid.UUID  `json:"memberId"`
}

// CreatedAgent is returned once, with the token and the mcp snippet.
type CreatedAgent struct {
	Agent   AIAgent `json:"agent"`
	Token   string  `json:"token"`
	MCPJSON string  `json:"mcpJson"`
}

// Board is the project board for one version.
type Board struct {
	Version      *Version        `json:"version"`
	Versions     []Version       `json:"versions"`
	Gates        []Gate          `json:"gates"`
	CurrentPhase string          `json:"currentPhase"`
	Requirements []BoardRow      `json:"requirements"`
	Blockers     []Blocker       `json:"blockers"`
	Dependencies []DependencyRef `json:"dependencies"`
	Deployments  []Deployment    `json:"deployments"`
	PendingMine  int             `json:"pendingMine"`
}

// Gate is one column of the version gate.
type Gate struct {
	Phase     string   `json:"phase"`
	Status    string   `json:"status"`
	PlannedOn string   `json:"plannedOn"`
	PassedOn  string   `json:"passedOn"`
	Approvers []string `json:"approvers"`
}

// BoardRow is one requirement on the matrix.
type BoardRow struct {
	Code      string   `json:"code"`
	Name      string   `json:"name"`
	Phases    []string `json:"phases"`
	TaskDone  int      `json:"taskDone"`
	TaskTotal int      `json:"taskTotal"`
	Blocker   string   `json:"blocker"`
}

// DocSummary is one online document in the tree.
type DocSummary struct {
	ID        uuid.UUID `json:"id"`
	Path      string    `json:"path"`
	Title     string    `json:"title"`
	UpdatedAt string    `json:"updatedAt"`
}

// DocRef is a requirement mentioned in a document.
type DocRef struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// Doc is an online document, including the sanitized HTML.
type Doc struct {
	ID           uuid.UUID `json:"id"`
	Path         string    `json:"path"`
	Title        string    `json:"title"`
	Body         string    `json:"body"`
	HTML         string    `json:"html"`
	RowVersion   int       `json:"rowVersion"`
	Requirements []DocRef  `json:"requirements"`
	UpdatedAt    string    `json:"updatedAt"`
}

// DocInput creates or replaces an online document. RowVersion 0 creates one.
type DocInput struct {
	Path       string
	Title      string
	Body       string
	RowVersion int
}

// DocVersion is one saved copy. HTML is set when two copies are compared.
type DocVersion struct {
	Number     int    `json:"number"`
	Title      string `json:"title"`
	HTML       string `json:"html,omitempty"`
	EditorName string `json:"editorName"`
	CreatedAt  string `json:"createdAt"`
}

// DocCompare is two saved copies, rendered.
type DocCompare struct {
	Left  DocVersion `json:"left"`
	Right DocVersion `json:"right"`
}

// DocPreview is sanitized HTML that has not been saved.
type DocPreview struct {
	HTML string `json:"html"`
}

// Attachment is a file hung on a requirement, task, bug, test case, comment, or document.
type Attachment struct {
	ID           uuid.UUID `json:"id"`
	ObjectType   string    `json:"objectType"`
	ObjectID     uuid.UUID `json:"objectId"`
	Filename     string    `json:"filename"`
	ContentType  string    `json:"contentType"`
	SizeBytes    int64     `json:"sizeBytes"`
	UploaderName string    `json:"uploaderName"`
	CreatedAt    string    `json:"createdAt"`
}

// Page is a list response. Items is never nil.
type Page[T any] struct {
	Items []T `json:"items"`
	Total int `json:"total"`
}

func listOf[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}
