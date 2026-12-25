package contracts

import (
	"context"
	"encoding/json"

	"citus/core/platform"
)

// What a language model may set in motion, and how (docs/ai.md):
//
//   - The model understands, analyses, proposes and starts things. Amounts,
//     rates, tax and balances are worked out by the core.
//   - An action runs the same business service the screens use. There is no
//     other way in: a model never gets SQL or a table.
//   - What changes the books only ever becomes a proposal. A signed-in person
//     approves it, and the ledger itself refuses to post for a model.
//   - Every action leaves a record, whatever became of it.

// AILevel is how much an action may do.
type AILevel string

const (
	// AIRead looks something up. It runs at once, in a transaction the
	// database keeps read-only.
	AIRead AILevel = "read"
	// AIDraft saves something that is not part of the books: a note, a draft.
	// It runs at once; anything it tried to post would be refused.
	AIDraft AILevel = "draft"
	// AIPost changes the books. It runs only when a person approves it.
	AIPost AILevel = "post"
)

// AIAction is something a module lets a model ask for. Run is the module's
// ordinary service behind a JSON input.
type AIAction struct {
	ID    string  // "bill.post"
	Level AILevel // what it may do
	Role  string  // the least role to run or approve it: "viewer", "accountant" or "admin"
	About string  // what it does, for the model
	Input string  // the JSON Schema of its input, for the model
	Run   func(ctx context.Context, tx platform.Tx, run AIRun) (AIOutcome, error)
}

// AIRun is one execution of an action.
type AIRun struct {
	// Key is the same for the same execution: use it as idempotency key.
	Key   string
	Input json.RawMessage
}

// Decode reads the input strictly: a field the action does not know is an
// error, not something to pass over.
func (r AIRun) Decode(v any) error { return decodeStrict(r.Input, v) }

// AIOutcome is what an action did. Answer is for the model; the rest says
// what was made, for the record.
type AIOutcome struct {
	Answer  any    `json:"-"`
	Kind    string `json:"kind,omitempty"`     // "bill"
	ID      string `json:"id,omitempty"`       // its id
	Number  string `json:"number,omitempty"`   // its number
	EntryID string `json:"entry_id,omitempty"` // its journal entry
}

// AIProposal is what a model wants done.
type AIProposal struct {
	Action  string
	Purpose string // the AIPurpose it came from
	Model   string // the model that proposed it (AIAnswer.Model)
	Ref     string // id of what it is about: an uploaded document
	Summary string // one line for the record: "Bill 1042 of Rogers, 113.00 CAD"
	Input   any    // the input proposed; it may still be incomplete
}

// AIActions carries out what models ask for and keeps the record. It is
// implemented by modules/ai.
type AIActions interface {
	// Tools lists the actions of these levels, to be described to a model.
	Tools(levels ...AILevel) []AIAction
	// Call runs an action for a model: a lookup or a draft at once, with no
	// more rights than the person it works for. One that posts becomes a
	// proposal, whose id is returned. It opens its own transactions.
	Call(ctx context.Context, company platform.CompanyID, p AIProposal) (AIOutcome, string, error)
	// Propose records what a model wants posted. Nothing else happens.
	Propose(ctx context.Context, tx platform.Tx, p AIProposal) (id string, err error)
	// Approve runs a proposal with the input the person saw and approved,
	// which may differ from the one proposed; both are kept. It refuses
	// unless a signed-in person with the action's role asked for it, and
	// refuses a proposal already decided on.
	Approve(ctx context.Context, tx platform.Tx, id string, input any) (AIOutcome, error)
	// Failed records why an approved proposal did not go through, after its
	// transaction was rolled back. It stays open.
	Failed(ctx context.Context, company platform.CompanyID, id string, problem error)
	// Close ends a proposal nobody will approve, or notes that what it did
	// was taken back. A proposal that is already closed is left alone.
	Close(ctx context.Context, tx platform.Tx, id, why string) error
}
