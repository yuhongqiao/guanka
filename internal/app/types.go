package app

import (
	"time"

	"github.com/google/uuid"

	"guanka/internal/domain"
)

// User is a person who can sign in. Password hashes never leave the service.
type User struct {
	Username           string     `json:"username,omitempty"`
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

// Project is one project the caller can see.
// OwnerName is the person responsible for the project.
// CurrentPhase is the current gate of the latest open version, the same value as the board.
// It is empty when the project has no open version, or every gate has passed or been skipped.
// Health is empty when the project is paused or closed. HealthReasons explains a red or yellow score.
type Project struct {
	ID             uuid.UUID  `json:"id"`
	Code           string     `json:"code"`
	Name           string     `json:"name"`
	MyRole         string     `json:"myRole,omitempty"`
	OwnerID        uuid.UUID  `json:"ownerId"`
	OwnerName      string     `json:"ownerName"`
	Status         string     `json:"status"`
	DepartmentID   *uuid.UUID `json:"departmentId,omitempty"`
	DepartmentName string     `json:"departmentName,omitempty"`
	Summary        string     `json:"summary,omitempty"`
	StartsOn       string     `json:"startsOn,omitempty"`
	EndsOn         string     `json:"endsOn,omitempty"`
	Template       string     `json:"template"`
	Onboarding     bool       `json:"onboarding"`
	CurrentVersion string     `json:"currentVersion"`
	CurrentPhase   string     `json:"currentPhase"`
	Health         string     `json:"health"`
	HealthReasons  []string   `json:"healthReasons"`
	MyTodoCount    int        `json:"myTodoCount"`
	AllowedActions []string   `json:"allowedActions"`
}

// ProjectPage is the project list. AllowedActions is what the caller may do on the list
// itself: "create" and "overview". Each item carries its own "edit".
type ProjectPage struct {
	Items          []Project `json:"items"`
	Total          int       `json:"total"`
	AllowedActions []string  `json:"allowedActions"`
}

// ProjectInput is a new project. Dates are YYYY-MM-DD or empty.
// An empty OwnerID makes the caller the owner. An empty Template uses the Chinese template.
// Onboarding opens the backfill window.
type ProjectInput struct {
	Code         string
	Name         string
	Summary      string
	DepartmentID string
	OwnerID      string
	StartsOn     string
	EndsOn       string
	Template     string
	Onboarding   bool
}

// ProjectPatch changes the profile. A nil pointer leaves the field as it is.
// An empty department or date clears it. An empty name is rejected.
// OwnerID, when set, must be an active human project manager of this project.
type ProjectPatch struct {
	Name         *string
	Summary      *string
	DepartmentID *string
	OwnerID      *string
	StartsOn     *string
	EndsOn       *string
	Status       *string
}

// WorkItem is one row on the workbench. DueOn is the due date, the run's end,
// or the day a blocker started. Ref is a test-run code or an agent name.
type WorkItem struct {
	Kind         string `json:"kind"`
	ID           string `json:"id"`
	Code         string `json:"code"`
	Title        string `json:"title"`
	Project      string `json:"project"`
	ProjectName  string `json:"projectName"`
	Status       string `json:"status"`
	DueOn        string `json:"dueOn,omitempty"`
	Overdue      bool   `json:"overdue"`
	Ref          string `json:"ref,omitempty"`
	Phase        string `json:"phase,omitempty"`
	Version      string `json:"version,omitempty"`
	Count        int    `json:"count,omitempty"`
	Applicant    string `json:"applicant,omitempty"`
	At           string `json:"at,omitempty"`
	RowVersion   int    `json:"rowVersion,omitempty"`
	Environment  string `json:"environment,omitempty"`
	Handler      string `json:"handler,omitempty"`
	HandlerAgent bool   `json:"handlerAgent,omitempty"`
	HandoffNote  string `json:"handoffNote,omitempty"`
	Outcome      string `json:"outcome,omitempty"`
	TaskRef      string `json:"taskRef,omitempty"`
	Blocked      bool   `json:"blocked,omitempty"`
	BlockReason  string `json:"blockReason,omitempty"`
}

// WorkGroup is one project's rows inside the selected workbench list.
type WorkGroup struct {
	Project     string     `json:"project"`
	ProjectName string     `json:"projectName"`
	Items       []WorkItem `json:"items"`
}

// DeskCounts is the workbench cards. Tasks follow the sprint filter.
// Claimable is always the active sprint and is not part of a project's to-do total.
// Project and search apply before the counts, category and pagination after.
type DeskCounts struct {
	Todos      int `json:"todos"`
	Handoffs   int `json:"handoffs"`
	Tasks      int `json:"tasks"`
	Bugs       int `json:"bugs"`
	Reviews    int `json:"reviews"`
	Cases      int `json:"cases"`
	Blockers   int `json:"blockers"`
	AgentTasks int `json:"agentTasks"`
	Claimable  int `json:"claimable"`
}

// Desk is the workbench: counts, the selected list grouped by project, my projects, and recent activity.
type Desk struct {
	Total    int         `json:"total"`
	Counts   DeskCounts  `json:"counts"`
	Groups   []WorkGroup `json:"groups"`
	Projects []Project   `json:"projects"`
	Activity []Activity  `json:"activity"`
}

// PortfolioQuery selects and sorts the overview. Limit 0 means the first 20 rows.
type PortfolioQuery struct {
	Status       string
	DepartmentID *uuid.UUID
	OwnerID      *uuid.UUID
	Health       string
	Q            string
	Sort         string
	Order        string
	Limit        int
	Offset       int
}

// PortfolioRow is one project on the overview.
type PortfolioRow struct {
	Code              string     `json:"code"`
	Name              string     `json:"name"`
	OwnerID           uuid.UUID  `json:"ownerId"`
	OwnerName         string     `json:"ownerName"`
	DepartmentID      *uuid.UUID `json:"departmentId,omitempty"`
	DepartmentName    string     `json:"departmentName,omitempty"`
	Status            string     `json:"status"`
	CurrentVersion    string     `json:"currentVersion"`
	CurrentPhase      string     `json:"currentPhase"`
	PhaseStatus       string     `json:"phaseStatus"`
	RequirementPassed int        `json:"requirementPassed"`
	RequirementTotal  int        `json:"requirementTotal"`
	Blockers          int        `json:"blockers"`
	PendingReviews    int        `json:"pendingReviews"`
	SevereBugs        int        `json:"severeBugs"`
	OverdueTasks      int        `json:"overdueTasks"`
	Health            string     `json:"health"`
	HealthReasons     []string   `json:"healthReasons"`
	LastActivity      *time.Time `json:"lastActivity,omitempty"`
}

// Portfolio is the overview. The four totals follow the filter, before paging.
type Portfolio struct {
	ActiveProjects int            `json:"activeProjects"`
	RedProjects    int            `json:"redProjects"`
	PendingReviews int            `json:"pendingReviews"`
	SevereBugs     int            `json:"severeBugs"`
	Items          []PortfolioRow `json:"items"`
	Total          int            `json:"total"`
}

// Member is a person or an AI on a project.
type Member struct {
	Username   string     `json:"username,omitempty"`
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
	ID                uuid.UUID      `json:"id"`
	Code              string         `json:"code"`
	Scope             string         `json:"scope"`
	Status            string         `json:"status"`
	Phases            []PhasePlan    `json:"phases"`
	PlanChanges       int            `json:"planChanges"`
	RequirementCount  int            `json:"requirementCount"`
	ReleasedCount     int            `json:"releasedCount"`
	RequirementPassed bool           `json:"requirementPassed"`
	ActiveSprints     []ActiveSprint `json:"activeSprints,omitempty"`
	AllowedActions    []string       `json:"allowedActions"`
}

// ActiveSprint is a sprint still in progress on a version.
// OpenTasks and OpenBugs are the work that is not finished or cancelled.
type ActiveSprint struct {
	ID        uuid.UUID `json:"id"`
	Code      string    `json:"code"`
	OpenTasks int       `json:"openTasks"`
	OpenBugs  int       `json:"openBugs"`
}

// PhasePlan is one phase's planned date on a version. Dates are YYYY-MM-DD or empty.
// BaselineOn is the first planned date. Adjusted is true when the current plan differs.
// PassedOn is set on the delivery list only, when that version gate has passed.
type PhasePlan struct {
	Phase      string `json:"phase"`
	PlannedOn  string `json:"plannedOn"`
	BaselineOn string `json:"baselineOn"`
	Adjusted   bool   `json:"adjusted"`
	PassedOn   string `json:"passedOn,omitempty"`
}

// Delivery is one version's delivery list.
type Delivery struct {
	Project      string            `json:"project"`
	ProjectName  string            `json:"projectName"`
	Version      string            `json:"version"`
	Scope        string            `json:"scope"`
	Status       string            `json:"status"`
	Phases       []PhasePlan       `json:"phases"`
	Released     int               `json:"released"`
	InProgress   int               `json:"inProgress"`
	Skipped      int               `json:"skipped"`
	Items        []DeliveryItem    `json:"items"`
	Removed      []DeliveryRemoval `json:"removed"`
	Leftovers    DeliveryLeftover  `json:"leftovers"`
	Baseline     *DeliveryBaseline `json:"baseline"`
	BaselineLine string            `json:"baselineLine"`
}

// DeliveryRemoval is a requirement moved out of this version after the requirement gate.
type DeliveryRemoval struct {
	Code   string `json:"code"`
	Name   string `json:"name"`
	To     string `json:"to"`
	Reason string `json:"reason"`
	At     string `json:"at"`
}

// DeliveryLeftover is what this version still owes: open bugs, unfinished
// external dependencies, requirements that were moved out, and requirements
// that have not passed release and are not fully skipped.
type DeliveryLeftover struct {
	Bugs             []DeliveryNamed           `json:"bugs"`
	Dependencies     []DeliveryNamed           `json:"dependencies"`
	Removed          []DeliveryRemoval         `json:"removed"`
	OpenRequirements []DeliveryOpenRequirement `json:"openRequirements"`
}

// DeliveryOpenRequirement is a requirement still unfinished in this version.
type DeliveryOpenRequirement struct {
	Code   string `json:"code"`
	Name   string `json:"name"`
	Phase  string `json:"phase"`
	Status string `json:"status"`
}

// DeliveryNamed is one bug or external dependency on the delivery list.
type DeliveryNamed struct {
	Code   string `json:"code,omitempty"`
	Name   string `json:"name"`
	Status string `json:"status,omitempty"`
}

// DeliveryBaseline is the latest baseline of the version shown on the delivery list.
type DeliveryBaseline struct {
	ID   string      `json:"id"`
	Name string      `json:"name"`
	At   string      `json:"at"`
	Docs []MasterRef `json:"docs"`
}

// DeliveryItem is one requirement on the delivery list.
// Backfill is set when the development phase was recorded as already passed and that phase has no tasks.
// Tasks in other phases do not count. It replaces the task count on the page, the HTML, and the CSV.
// A requirement with a development task keeps the task count.
type DeliveryItem struct {
	Code         string             `json:"code"`
	Name         string             `json:"name"`
	Class        string             `json:"class"`
	Phases       []DeliveryPhase    `json:"phases"`
	DoneTasks    int                `json:"doneTasks"`
	Backfill     string             `json:"backfill,omitempty"`
	Evidence     []string           `json:"evidence"`
	Links        []string           `json:"links"`
	CaseCount    int                `json:"caseCount"`
	Passed       int                `json:"passed"`
	Failed       int                `json:"failed"`
	PassRate     int                `json:"passRate"`
	OpenBugs     int                `json:"openBugs"`
	Deployments  []DeliveryDeploy   `json:"deployments"`
	Boundaries   []DeliveryBoundary `json:"boundaries"`
	Appended     bool               `json:"appended"`
	AppendReason string             `json:"appendReason,omitempty"`
}

// DeliveryPhase is one phase status on a delivery row.
// PassedOn is the day it passed. A backfilled phase uses the date that was recorded,
// not the day of the backfill. Empty when the phase has not passed.
type DeliveryPhase struct {
	Phase    string `json:"phase"`
	Status   string `json:"status"`
	PassedOn string `json:"passedOn,omitempty"`
}

// DeliveryDeploy is the latest live deployment of a requirement to one environment.
type DeliveryDeploy struct {
	Environment string `json:"environment"`
	Purpose     string `json:"purpose"`
	At          string `json:"at"`
}

// DeliveryBoundary is something that still cannot be accepted as done.
// Kind is leftover, blocker, dependency, or skipped.
// Text stays the Chinese sentence used by print and CSV.
// Name, party, summary, waitingOn, phase, and note are the parts the page
// translates for the signed-in language.
type DeliveryBoundary struct {
	Kind      string `json:"kind"`
	Text      string `json:"text"`
	Status    string `json:"status,omitempty"`
	Deadline  string `json:"deadline,omitempty"`
	Needed    string `json:"needed,omitempty"`
	Name      string `json:"name,omitempty"`
	Party     string `json:"party,omitempty"`
	Summary   string `json:"summary,omitempty"`
	WaitingOn string `json:"waitingOn,omitempty"`
	Phase     string `json:"phase,omitempty"`
	Note      string `json:"note,omitempty"`
}

// PlanChange is one later change to a phase's planned date.
type PlanChange struct {
	ID            uuid.UUID `json:"id"`
	Phase         string    `json:"phase"`
	OldPlanned    string    `json:"oldPlanned"`
	NewPlanned    string    `json:"newPlanned"`
	Reason        string    `json:"reason"`
	ChangedBy     string    `json:"changedBy"`
	CreatedAt     string    `json:"createdAt"`
	Kind          string    `json:"kind"`
	Action        string    `json:"action,omitempty"`
	Requirements  []string  `json:"requirements,omitempty"`
	FromVersion   string    `json:"fromVersion,omitempty"`
	ToVersion     string    `json:"toVersion,omitempty"`
	FromKind      string    `json:"fromKind,omitempty"`
	ArchiveChange bool      `json:"archiveChange,omitempty"`
	MilestoneID   string    `json:"milestoneId,omitempty"`
	MilestoneCode string    `json:"milestoneCode,omitempty"`
	MilestoneName string    `json:"milestoneName,omitempty"`
}

// RequirementBugs is included only in the lightweight list view.
type RequirementBugs struct {
	Total    int `json:"total"`
	Unclosed int `json:"unclosed"`
}

// Requirement is the detail the requirement page reads.
type Requirement struct {
	ProductID           *uuid.UUID `json:"productId,omitempty"`
	DeveloperID         *uuid.UUID `json:"developerId,omitempty"`
	TesterID            *uuid.UUID `json:"testerId,omitempty"`
	Handoff             string     `json:"handoff,omitempty"`
	HandoffNote         string     `json:"handoffNote,omitempty"`
	TestEnvironment     string     `json:"testEnvironment,omitempty"`
	HandoffActions      []string   `json:"handoffActions,omitempty"`
	QuickTarget         string     `json:"quickTarget,omitempty"`
	QuickBlocked        string     `json:"quickBlocked,omitempty"`
	ModuleID            *uuid.UUID `json:"moduleId,omitempty"`
	ModuleName          string     `json:"moduleName,omitempty"`
	DueOn               string     `json:"dueOn,omitempty"`
	RegisteredKind      string     `json:"registeredKind,omitempty"`
	RegisteredBy        string     `json:"registeredBy,omitempty"`
	BusinessConfirmedBy string     `json:"businessConfirmedBy,omitempty"`
	BusinessConfirmedAt string     `json:"businessConfirmedAt,omitempty"`

	RowVersion        int                     `json:"rowVersion"`
	ClosedAt          string                  `json:"closedAt,omitempty"`
	ArchivedAfterGate bool                    `json:"archivedAfterGate,omitempty"`
	NoAcceptance      bool                    `json:"noAcceptance,omitempty"`
	DeletedAt         string                  `json:"deletedAt,omitempty"`
	AllowedActions    []string                `json:"allowedActions"`
	ID                uuid.UUID               `json:"id"`
	Code              string                  `json:"code"`
	Name              string                  `json:"name"`
	Priority          string                  `json:"priority"`
	DocPath           string                  `json:"docPath"`
	OwnerID           *uuid.UUID              `json:"ownerId,omitempty"`
	Version           string                  `json:"version"`
	Phases            []PhaseState            `json:"phases"`
	Body              string                  `json:"body"`
	BodyHTML          string                  `json:"bodyHtml"`
	Acceptance        string                  `json:"acceptance"`
	SortOrder         int                     `json:"sortOrder"`
	StoryPoints       *float64                `json:"storyPoints,omitempty"`
	Source            string                  `json:"source"`
	RaisedBy          string                  `json:"raisedBy"`
	ConfirmedBy       string                  `json:"confirmedBy"`
	ConfirmVia        string                  `json:"confirmVia"`
	ConfirmedAt       string                  `json:"confirmedAt,omitempty"`
	Related           string                  `json:"related,omitempty"`
	Relation          string                  `json:"relation,omitempty"`
	AffectedDocs      []string                `json:"affectedDocs"`
	CurrentPhase      string                  `json:"currentPhase"`
	BodyLocked        bool                    `json:"bodyLocked"`
	TaskCount         int                     `json:"taskCount"`
	Bugs              *RequirementBugs        `json:"bugs,omitempty"`
	CreatedAt         string                  `json:"createdAt"`
	UpdatedAt         string                  `json:"updatedAt"`
	Children          []RequirementLink       `json:"children"`
	ChangeSource      string                  `json:"changeSource,omitempty"`
	Revisions         []RequirementRevision   `json:"revisions"`
	Dependencies      []DependencyRef         `json:"dependencies,omitempty"`
	Deployments       []RequirementDeployment `json:"deployments,omitempty"`
	Appended          bool                    `json:"appended"`
	AppendReason      string                  `json:"appendReason,omitempty"`
	AppendedAt        string                  `json:"appendedAt,omitempty"`
	PlacementNote     string                  `json:"placementNote,omitempty"`
}

// StartNextResult is a batch start. Failed requirements are listed and the others still start.
type StartNextResult struct {
	Started []Requirement  `json:"started"`
	Failed  []StartFailure `json:"failed"`
}

// StartFailure is one requirement whose current phase could not be started.
// Error is a stable code. Status is the current phase status when Error is
// PHASE_ALREADY_STARTED.
type StartFailure struct {
	Code   string `json:"code"`
	Error  string `json:"error"`
	Status string `json:"status,omitempty"`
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
	ID             uuid.UUID  `json:"id"`
	Code           string     `json:"code"`
	Ref            string     `json:"ref"`
	Name           string     `json:"name"`
	Phase          string     `json:"phase"`
	Status         string     `json:"status"`
	DoneWhen       string     `json:"doneWhen"`
	Evidence       string     `json:"evidence,omitempty"`
	RowVersion     int        `json:"rowVersion"`
	Requirement    string     `json:"requirement,omitempty"`
	Version        string     `json:"version"`
	AssigneeKind   string     `json:"assigneeKind,omitempty"`
	AssigneeName   string     `json:"assigneeName,omitempty"`
	AssigneeOwner  string     `json:"assigneeOwner,omitempty"`
	AssigneeID     string     `json:"assigneeId,omitempty"`
	Priority       int        `json:"priority"`
	DueOn          string     `json:"dueOn,omitempty"`
	EstimateHours  *float64   `json:"estimateHours,omitempty"`
	SpentHours     *float64   `json:"spentHours,omitempty"`
	RemainingHours *float64   `json:"remainingHours,omitempty"`
	Overdue        bool       `json:"overdue"`
	Sprint         string     `json:"sprint,omitempty"`
	AllowedActions []string   `json:"allowedActions"`
	WBS            string     `json:"wbs,omitempty"`
	LineID         string     `json:"lineId,omitempty"`
	Line           string     `json:"line,omitempty"`
	LinePosition   int        `json:"linePosition,omitempty"`
	StartsOn       string     `json:"startsOn,omitempty"`
	Workdays       int        `json:"workdays,omitempty"`
	Predecessors   []PlanLink `json:"predecessors,omitempty"`
	Successors     []PlanLink `json:"successors,omitempty"`
	Conflicts      []string   `json:"conflicts,omitempty"`
	Unfinished     []string   `json:"unfinished,omitempty"`
	OverdueDays    int        `json:"overdueDays,omitempty"`
}

// Effort is one time entry on a task.
type Effort struct {
	ID             uuid.UUID `json:"id"`
	ActorKind      string    `json:"actorKind"`
	ActorName      string    `json:"actorName"`
	ActorOwner     string    `json:"actorOwner,omitempty"`
	SpentOn        string    `json:"spentOn"`
	Hours          float64   `json:"hours"`
	RemainingHours *float64  `json:"remainingHours,omitempty"`
	Note           string    `json:"note"`
}

// TaskImportLine is one row of a task import, before or after it is written.
type TaskImportLine struct {
	Line         int    `json:"line"`
	OK           bool   `json:"ok"`
	Reason       string `json:"reason,omitempty"`
	Requirement  string `json:"requirement"`
	Phase        string `json:"phase"`
	Name         string `json:"name"`
	DoneWhen     string `json:"doneWhen"`
	Assignee     string `json:"assignee"`
	Estimate     string `json:"estimate"`
	Due          string `json:"due"`
	WBS          string `json:"wbs,omitempty"`
	WBSNote      string `json:"wbsNote,omitempty"`
	LineName     string `json:"lineName,omitempty"`
	Start        string `json:"start,omitempty"`
	Predecessors string `json:"predecessors,omitempty"`
}

// TaskImport is a preview or the tasks a confirmed import created.
type TaskImport struct {
	Lines    []TaskImportLine `json:"lines"`
	Tasks    []Task           `json:"tasks"`
	NewLines []string         `json:"newLines"`
}

// Review is a phase review and its ballots.
type Review struct {
	ID                    uuid.UUID       `json:"id"`
	Version               string          `json:"version"`
	Phase                 string          `json:"phase"`
	Status                string          `json:"status"`
	SelfCheck             string          `json:"selfCheck"`
	Issues                string          `json:"issues,omitempty"`
	Deadline              string          `json:"deadline,omitempty"`
	ApplicantName         string          `json:"applicantName"`
	ApplicantKind         string          `json:"applicantKind"`
	OwnerName             string          `json:"ownerName,omitempty"`
	Items                 []ReviewItem    `json:"items"`
	ApprovedDocs          []MasterRef     `json:"approvedDocs"`
	CurrentDocs           []MasterRef     `json:"currentDocs"`
	Previous              *ReviewNeighbor `json:"previous,omitempty"`
	Next                  *ReviewNeighbor `json:"next,omitempty"`
	Approvers             []Ballot        `json:"approvers"`
	Criteria              []string        `json:"criteria"`
	Testing               []TestingFact   `json:"testing"`
	ApprovedTesting       []TestingFact   `json:"approvedTesting"`
	TestGaps              []TestGap       `json:"testGaps"`
	ProductionDeployments []Deployment    `json:"productionDeployments,omitempty"`
	AllowedActions        []string        `json:"allowedActions"`
	CreatedAt             time.Time       `json:"createdAt"`
}

// ReviewNeighbor is the previous or next review of the same version and phase
// whose requirements overlap. Withdrawn reviews are left out.
type ReviewNeighbor struct {
	ID        uuid.UUID `json:"id"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

// Rejection is the latest non-withdrawn review of a requirement's in-progress phase
// when that review did not pass. Comments are "name：comment" for each reject vote.
type Rejection struct {
	ReviewID uuid.UUID `json:"reviewId"`
	Phase    string    `json:"phase"`
	Date     string    `json:"date"`
	Comments []string  `json:"comments"`
}

// ReviewItem is one requirement covered by a review, with the links typed at request time.
// Files is omitted when no snapshot was stored. SyncedAt is the latest successful
// sync those statuses were compared with. SyncFailedAt is set when a later sync
// failed; the file statuses still come from SyncedAt.
type ReviewItem struct {
	Requirement   string       `json:"requirement"`
	Name          string       `json:"name"`
	Links         []string     `json:"links"`
	Files         []ReviewFile `json:"files,omitempty"`
	SyncedAt      *time.Time   `json:"syncedAt,omitempty"`
	SyncFailedAt  *time.Time   `json:"syncFailedAt,omitempty"`
	MasterDocHint *MasterHint  `json:"masterDocHint,omitempty"`
	ResolvedBugs  []string     `json:"resolvedBugs,omitempty"`
	NoAcceptance  bool         `json:"noAcceptance,omitempty"`
	Tasks         []ReviewTask `json:"tasks"`
}

// ReviewFile is one repository file associated with a covered requirement.
// Commit is the commit stored when the review was requested. It is empty for a
// file that became associated only after the request.
// Status is unchanged, changed, deleted, or added.
// CurrentCommit is set when Status is changed.
type ReviewFile struct {
	Path          string `json:"path"`
	Kind          string `json:"kind"`
	Title         string `json:"title"`
	Commit        string `json:"commit,omitempty"`
	Status        string `json:"status"`
	CurrentCommit string `json:"currentCommit,omitempty"`
}

// ReviewTask is one task of a covered requirement in the review's phase.
// It is the task as it is now. AssigneeOwner is set when an AI did the work.
type ReviewTask struct {
	Ref           string `json:"ref"`
	Name          string `json:"name"`
	AssigneeKind  string `json:"assigneeKind,omitempty"`
	AssigneeName  string `json:"assigneeName,omitempty"`
	AssigneeOwner string `json:"assigneeOwner,omitempty"`
	Status        string `json:"status"`
	DoneWhen      string `json:"doneWhen"`
	Evidence      string `json:"evidence"`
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
	VotedAt    time.Time `json:"-"`
}

// Check is one gate criterion judged on a ballot. Result is pass, fail or na.
type Check struct {
	Text   string `json:"text"`
	Result string `json:"result"`
}

// Blocker is something a requirement is waiting on.
type Blocker struct {
	ID                 uuid.UUID  `json:"id"`
	Summary            string     `json:"summary"`
	WaitingOn          string     `json:"waitingOn"`
	StartedOn          string     `json:"startedOn"`
	Status             string     `json:"status"`
	Requirements       []string   `json:"requirements"`
	DependencyID       *uuid.UUID `json:"dependencyId,omitempty"`
	DependencyName     string     `json:"dependencyName,omitempty"`
	DependencyStatus   string     `json:"dependencyStatus,omitempty"`
	DependencyAgreedOn string     `json:"dependencyAgreedOn,omitempty"`
	DependencyArrived  bool       `json:"dependencyArrived,omitempty"`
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
	ID         uuid.UUID     `json:"id"`
	Action     string        `json:"action"`
	Label      string        `json:"label"`
	Note       *ActivityNote `json:"note,omitempty"`
	ActorKind  string        `json:"actorKind"`
	ActorName  string        `json:"actorName"`
	OwnerName  string        `json:"ownerName,omitempty"`
	ObjectType string        `json:"objectType"`
	ObjectID   string        `json:"objectId,omitempty"`
	Project    string        `json:"project,omitempty"`
	CreatedAt  time.Time     `json:"createdAt"`
}

// AIAgent is an AI member. The token is not included.
type AIAgent struct {
	Grants          *domain.MemberGrants `json:"grants,omitempty"`
	EffectiveGrants *domain.MemberGrants `json:"effectiveGrants,omitempty"`
	ID              uuid.UUID            `json:"id"`
	Name            string               `json:"name"`
	Kind            string               `json:"kind"`
	Role            string               `json:"role"`
	Enabled         bool                 `json:"enabled"`
	OwnerName       string               `json:"ownerName"`
	LastUsedAt      *time.Time           `json:"lastUsedAt,omitempty"`
	MemberID        uuid.UUID            `json:"memberId"`
}

// CreatedAgent is returned once, with the token and the mcp snippet.
type CreatedAgent struct {
	Agent   AIAgent `json:"agent"`
	Token   string  `json:"token"`
	MCPJSON string  `json:"mcpJson"`
}

// Board is the project board for one version.
type Board struct {
	Version          *Version           `json:"version"`
	Versions         []Version          `json:"versions"`
	Gates            []Gate             `json:"gates"`
	CurrentPhase     string             `json:"currentPhase"`
	Requirements     []BoardRow         `json:"requirements"`
	Blockers         []Blocker          `json:"blockers"`
	Dependencies     []DependencyRef    `json:"dependencies"`
	Deployments      []Deployment       `json:"deployments"`
	PendingMine      int                `json:"pendingMine"`
	VersionTaskDone  int                `json:"versionTaskDone"`
	VersionTaskTotal int                `json:"versionTaskTotal"`
	RepoBound        bool               `json:"repoBound"`
	LintOpen         int                `json:"lintOpen"`
	Environments     []BoardEnvironment `json:"environments"`
	Milestones       BoardMilestones    `json:"milestones"`
}

// BoardMilestones is the milestone block on the board. Overdue is every
// milestone whose date is before today. Next is the soonest one that is not
// overdue and not reached. A version with none has an empty overdue list.
type BoardMilestones struct {
	Overdue []BoardMilestone `json:"overdue"`
	Next    *BoardMilestone  `json:"next,omitempty"`
}

// BoardMilestone is one milestone on the board.
type BoardMilestone struct {
	ID     uuid.UUID `json:"id"`
	Code   string    `json:"code"`
	Name   string    `json:"name"`
	Date   string    `json:"date"`
	Days   int       `json:"days"`
	Done   int       `json:"done"`
	Linked int       `json:"linked"`
}

// BoardEnvironment is one environment an AI can deploy to. Credentials lists
// only test secrets marked for an AI, and never includes the secret itself.
type BoardEnvironment struct {
	ID              uuid.UUID         `json:"id"`
	Name            string            `json:"name"`
	Purpose         string            `json:"purpose"`
	URL             string            `json:"url"`
	Note            string            `json:"note"`
	DeployedVersion string            `json:"deployedVersion"`
	DeployedCommit  string            `json:"deployedCommit"`
	Credentials     []BoardCredential `json:"credentials"`
}

// BoardCredential names a test secret an AI may read. The content stays out.
type BoardCredential struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Kind string    `json:"kind"`
}

// Gate is one column of the version gate.
type Gate struct {
	Phase     string   `json:"phase"`
	Status    string   `json:"status"`
	PlannedOn string   `json:"plannedOn"`
	PassedOn  string   `json:"passedOn"`
	Approvers []string `json:"approvers"`
	Appended  int      `json:"appended"`
	Passed    int      `json:"passed"`
	Total     int      `json:"total"`
}

// BoardRow is one requirement on the matrix.
type BoardRow struct {
	Code         string     `json:"code"`
	Name         string     `json:"name"`
	OwnerID      string     `json:"ownerId,omitempty"`
	OwnerName    string     `json:"ownerName,omitempty"`
	Phases       []string   `json:"phases"`
	TaskDone     int        `json:"taskDone"`
	TaskTotal    int        `json:"taskTotal"`
	Blocker      string     `json:"blocker"`
	Appended     bool       `json:"appended"`
	AppendReason string     `json:"appendReason,omitempty"`
	Rejection    *Rejection `json:"rejection,omitempty"`
	NoAcceptance bool       `json:"noAcceptance,omitempty"`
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
