package httpapi

// ActorRef is a person or an AI, in the shape every list uses.
type ActorRef struct {
	Kind      string `json:"kind" enum:"human,agent,system" doc:"Who did it"`
	ID        string `json:"id,omitempty" doc:"User or agent id"`
	Name      string `json:"name" doc:"Display name"`
	OwnerName string `json:"ownerName,omitempty" doc:"The person responsible for an AI"`
}

func actorRef(kind, id, name, owner string) ActorRef {
	return ActorRef{Kind: kind, ID: id, Name: name, OwnerName: owner}
}
