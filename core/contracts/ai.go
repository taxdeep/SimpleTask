package contracts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"citus/core/platform"
)

// AI is how a module has a language model do something. The module says what
// for; which model answers, its key, the limits and the usage are the AI
// module's business (modules/ai, docs/ai.md). A model only ever proposes:
// whoever asks must check the answer, and a person decides.
type AI interface {
	// Ready tells whether a purpose can be served for the company of tx now.
	Ready(ctx context.Context, tx platform.Tx, purpose string) (AIReady, error)
	// Ask sends one question. It opens its own short transactions, so it must
	// not be called inside one: an answer can take minutes. Long numbers in
	// the texts of the user's turns are masked on the way out.
	Ask(ctx context.Context, company platform.CompanyID, q AIQuestion) (AIAnswer, error)
}

// AIFeature is something a module does with AI. A company can turn each
// feature off.
type AIFeature struct {
	ID       string // "intake"
	Purposes []AIPurpose
}

// AIPurpose is one kind of question. System administrators can give each its
// own model.
type AIPurpose struct {
	ID       string // "intake.read": the feature's ID and a name
	Pictures bool   // it may send pictures
}

// AIReady is the state of a purpose. Code says why it is not ready: ai.off,
// ai.feature_off, ai.no_model or ai.limit_reached.
type AIReady struct {
	OK    bool
	Code  string
	Msg   string
	Model string
}

// Err is the refusal of a purpose that is not ready.
func (r AIReady) Err() error {
	if r.OK {
		return nil
	}
	return &AIError{Code: r.Code, Msg: r.Msg}
}

// AIQuestion is a conversation that ends with a turn of the user.
type AIQuestion struct {
	Purpose string
	Ref     string // id of what it is about, kept with the usage
	System  string // instructions; never put data of a document here
	Turns   []AITurn
	JSON    bool // the answer is to be one JSON object
}

// AITurn is what the user, or before that the model, said.
type AITurn struct {
	Model bool
	Parts []AIPart
}

// AIPart is a text or, with Data, a picture.
type AIPart struct {
	Text string
	MIME string
	Data []byte
}

// AIAnswer is what the model said. Cut: it ran out of room.
type AIAnswer struct {
	Text  string
	Cut   bool
	Model string // which model it was
}

// Decode reads the JSON object of the answer, also when the model wrapped it
// in a code block or a sentence.
func (a AIAnswer) Decode(v any) error {
	if !utf8.ValidString(a.Text) {
		return errors.New("not text")
	}
	i, j := strings.IndexByte(a.Text, '{'), strings.LastIndexByte(a.Text, '}')
	if i < 0 || j < i {
		return errors.New("no JSON object")
	}
	return json.Unmarshal([]byte(a.Text[i:j+1]), v)
}

// AIError is an error with a code the screens know ("ai.busy").
type AIError struct{ Code, Msg string }

func (e *AIError) Error() string { return e.Msg }

func decodeStrict(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	return d.Decode(v)
}
