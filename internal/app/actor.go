package app

import "github.com/google/uuid"

// Kind is who performed an action. It is stored on activity.actor_kind.
type Kind string

const (
	KindHuman  Kind = "human"
	KindAgent  Kind = "agent"
	KindSystem Kind = "system"
)

// Source is where the action came from. It is stored on activity.source.
type Source string

const (
	SourceWeb     Source = "web"
	SourceMCP     Source = "mcp"
	SourceWebhook Source = "webhook"
	SourceJob     Source = "job"
)

// Actor is the caller of an app method. HTTP builds a human from the session.
// MCP builds an agent from the token. The function receives the actor as an
// argument; it is not read from the context.
type Actor struct {
	Kind    Kind
	UserID  uuid.UUID // set for a human
	AgentID uuid.UUID // set for an agent
	OwnerID uuid.UUID // the human responsible for an agent; not stored again on activity
	Source  Source
}

// Human returns the actor for a signed-in person.
func Human(userID uuid.UUID, source Source) Actor {
	return Actor{Kind: KindHuman, UserID: userID, Source: source}
}

// Agent returns the actor for an AI. ownerID is the human responsible for it.
func Agent(agentID, ownerID uuid.UUID, source Source) Actor {
	return Actor{Kind: KindAgent, AgentID: agentID, OwnerID: ownerID, Source: source}
}

// System returns the actor for a job or other process with no person behind it.
func System(source Source) Actor {
	return Actor{Kind: KindSystem, Source: source}
}
