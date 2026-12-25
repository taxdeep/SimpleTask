package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"

	"citus/core/contracts"
)

func refuse(code, msg string) error { return &contracts.AIError{Code: "ai." + code, Msg: msg} }

// target is a model ready to be asked.
type target struct {
	id        string // "" for the one in the server's configuration
	provider  string // its name
	baseURL   string
	key       string
	model     string
	vision    *bool // nil: not tested
	priceIn   *float64
	priceOut  *float64
	keyBroken bool // the stored key cannot be decrypted
}

func (t target) cost(in, out int64) *float64 {
	if t.priceIn == nil || t.priceOut == nil {
		return nil
	}
	c := (float64(in)**t.priceIn + float64(out)**t.priceOut) / 1e6
	return &c
}

// The wire format: OpenAI's chat completions, which most services offer.
type message struct {
	Role    string `json:"role"`
	Content any    `json:"content"` // string or []part
}

type part struct {
	Type     string    `json:"type"`
	Text     string    `json:"text,omitempty"`
	ImageURL *imageURL `json:"image_url,omitempty"`
}

type imageURL struct {
	URL string `json:"url"`
}

type answer struct {
	contracts.AIAnswer
	In, Out int64
}

func messages(q contracts.AIQuestion) []message {
	var out []message
	if q.System != "" {
		out = append(out, message{Role: "system", Content: q.System})
	}
	for _, t := range q.Turns {
		role, hide := "user", mask
		if t.Model {
			role, hide = "assistant", func(s string) string { return s }
		}
		var parts []part
		plain := true
		var text strings.Builder
		for _, p := range t.Parts {
			if p.Data != nil {
				plain = false
				parts = append(parts, part{Type: "image_url", ImageURL: &imageURL{URL: "data:" + p.MIME + ";base64," + base64.StdEncoding.EncodeToString(p.Data)}})
				continue
			}
			s := hide(p.Text)
			parts = append(parts, part{Type: "text", Text: s})
			if text.Len() > 0 {
				text.WriteString("\n")
			}
			text.WriteString(s)
		}
		// Text alone goes as a plain string: every service takes that.
		if plain {
			out = append(out, message{Role: role, Content: text.String()})
		} else {
			out = append(out, message{Role: role, Content: parts})
		}
	}
	return out
}

func hasPicture(q contracts.AIQuestion) bool {
	return slices.ContainsFunc(q.Turns, func(t contracts.AITurn) bool {
		return slices.ContainsFunc(t.Parts, func(p contracts.AIPart) bool { return p.Data != nil })
	})
}

// ask sends a question to one model. Services that are busy get a second and
// a third chance.
func (s *Service) ask(ctx context.Context, t target, q contracts.AIQuestion) (answer, error) {
	if t.keyBroken {
		return answer{}, refuse("key_lost", "the stored API key cannot be read; enter it again")
	}
	msgs, picture := messages(q), hasPicture(q)
	for try := 0; ; try++ {
		a, again, err := s.once(ctx, t, msgs, picture, q.JSON)
		if err == nil || !again || try == 2 {
			return a, err
		}
		select {
		case <-ctx.Done():
			return a, ctx.Err()
		case <-time.After(s.RetryWait * time.Duration(try+1)):
		}
	}
}

func (s *Service) once(ctx context.Context, t target, msgs []message, picture, asJSON bool) (a answer, again bool, err error) {
	body := map[string]any{"model": t.model, "messages": msgs}
	// Some services do not know response_format; that is remembered.
	noFormat := t.baseURL + "|" + t.model
	_, known := s.plain.Load(noFormat)
	formatted := asJSON && !known
	if formatted {
		body["response_format"] = map[string]string{"type": "json_object"}
	}
	b, err := json.Marshal(body)
	if err != nil {
		return a, false, err
	}
	status, raw, err := s.http(ctx, t, http.MethodPost, "/chat/completions", b)
	if err != nil {
		return a, ctx.Err() == nil, err
	}
	if status != http.StatusOK {
		msg := t.hide(errorText(raw))
		if status == http.StatusBadRequest && formatted && strings.Contains(strings.ToLower(msg), "response_format") {
			s.plain.Store(noFormat, true)
			return s.once(ctx, t, msgs, picture, asJSON)
		}
		err, again = failure(status, msg, picture)
		return a, again, err
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			In  int64 `json:"prompt_tokens"`
			Out int64 `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || len(out.Choices) == 0 {
		return a, false, refuse("failed", "the service's answer is not in the OpenAI format; check the address")
	}
	ch := out.Choices[0]
	a = answer{AIAnswer: contracts.AIAnswer{Text: ch.Message.Content, Cut: ch.FinishReason == "length"}, In: out.Usage.In, Out: out.Usage.Out}
	if a.In == 0 { // some services do not count: about four bytes a token
		a.In, a.Out = int64(len(b)/4), int64(len(a.Text)/4)
	}
	return a, false, nil
}

// http sends a request and reads the whole answer.
func (s *Service) http(ctx context.Context, t target, method, path string, body []byte) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, t.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, refuse("bad_url", "the address of the service is not valid")
	}
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	if t.key != "" {
		req.Header.Set("Authorization", "Bearer "+t.key)
	}
	res, err := s.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return 0, nil, ctx.Err()
		}
		return 0, nil, refuse("busy", "the service cannot be reached: "+t.hide(err.Error()))
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return 0, nil, refuse("busy", "the service's answer was cut off")
	}
	return res.StatusCode, raw, nil
}

// failure tells what an answer other than 200 means, and whether it is worth
// asking again.
func failure(status int, msg string, picture bool) (err error, again bool) {
	low := strings.ToLower(msg)
	switch {
	case status == http.StatusUnauthorized, status == http.StatusForbidden:
		return refuse("auth", "the service refused the API key: "+msg), false
	case status == http.StatusPaymentRequired, strings.Contains(low, "quota"), strings.Contains(low, "billing"), strings.Contains(low, "balance"):
		return refuse("quota", "the account with the service has no credit left: "+msg), false
	case status == http.StatusNotFound:
		return refuse("model", "the service does not know this model or address: "+msg), false
	case status == http.StatusTooManyRequests, status >= 500:
		return refuse("busy", "the service is busy: "+msg), true
	case picture:
		return refuse("no_vision", "the model did not accept a picture: "+msg), false
	}
	return refuse("failed", fmt.Sprintf("the service answered %d: %s", status, msg)), false
}

// hide keeps the key out of messages and logs.
func (t target) hide(s string) string {
	if t.key != "" {
		s = strings.ReplaceAll(s, t.key, "***")
	}
	return clean(s, 300)
}

func errorText(raw []byte) string {
	var e struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
	}
	if json.Unmarshal(raw, &e) == nil {
		var in struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(e.Error, &in) == nil && in.Message != "" {
			return in.Message
		}
		if e.Message != "" {
			return e.Message
		}
	}
	return string(raw[:min(len(raw), 500)])
}

// clean makes a text one line of at most limit characters.
func clean(s string, limit int) string {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || !unicode.IsPrint(r) }), " ")
	if r := []rune(s); len(r) > limit {
		s = strings.TrimSpace(string(r[:limit]))
	}
	return s
}
