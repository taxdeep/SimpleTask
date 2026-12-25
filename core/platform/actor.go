package platform

import (
	"context"
	"slices"
)

// Actor is who is behind a piece of work, as opposed to on whose behalf it is
// done (UserID). A background job or a language model may work for a user, but
// only a request the user made is that user's decision.
type Actor struct {
	kind  actorKind
	roles []string
}

type actorKind int

const (
	actorProgram actorKind = iota // the program itself: a job, a start-up task
	actorPerson
	actorAI
)

type actorKey struct{}

// ContextAsPerson marks work as asked for by a signed-in person with these
// roles, the lesser ones included. Only what authenticates a request
// (core/http) may call it.
func ContextAsPerson(ctx context.Context, roles ...string) context.Context {
	return context.WithValue(ctx, actorKey{}, Actor{kind: actorPerson, roles: roles})
}

// ContextAsAI marks work as driven by a language model. The roles of the
// person it works for stay, so it can see no more than they can; the right to
// decide does not: the ledger refuses to post for it.
func ContextAsAI(ctx context.Context) context.Context {
	return context.WithValue(ctx, actorKey{}, Actor{kind: actorAI, roles: ActorOf(ctx).roles})
}

// ActorOf tells who is behind the work of ctx.
func ActorOf(ctx context.Context) Actor {
	a, _ := ctx.Value(actorKey{}).(Actor)
	return a
}

// Person reports whether a person asked for this, in a request of their own.
func (a Actor) Person() bool { return a.kind == actorPerson }

// AI reports whether a language model is driving.
func (a Actor) AI() bool { return a.kind == actorAI }

// Has reports whether the person has a role, or a higher one.
func (a Actor) Has(role string) bool { return slices.Contains(a.roles, role) }
