package intake

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"math/rand/v2"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

// AIConfig is the model that reads documents: any service with OpenAI's
// chat completions interface. It is set on the server and never stored in
// the database or shown.
type AIConfig struct {
	BaseURL string // e.g. https://api.openai.com/v1
	Key     string // may be empty for a model of one's own
	Model   string
	// Prices per million tokens in US dollars, only to estimate the cost; 0
	// when not known.
	PriceIn, PriceOut float64
}

// Enabled reports whether a model is set up.
func (c AIConfig) Enabled() bool { return c.BaseURL != "" && c.Model != "" }

type aiClient struct {
	cfg  AIConfig
	http *http.Client
	// plain: the service does not know response_format.
	plain atomic.Bool
	wait  time.Duration // before a second try
}

func newAI(cfg AIConfig) *aiClient {
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	return &aiClient{cfg: cfg, http: &http.Client{Timeout: 4 * time.Minute}, wait: 3 * time.Second}
}

type part struct {
	Type     string    `json:"type"`
	Text     string    `json:"text,omitempty"`
	ImageURL *imageURL `json:"image_url,omitempty"`
}

type imageURL struct {
	URL string `json:"url"`
}

func text(s string) part { return part{Type: "text", Text: s} }

func picture(mime string, b []byte) part {
	return part{Type: "image_url", ImageURL: &imageURL{URL: "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(b)}}
}

type message struct {
	Role    string `json:"role"`
	Content any    `json:"content"` // string or []part
}

// answer is what the model said and what it cost.
type answer struct {
	Text    string
	Cut     bool // it ran out of room
	In, Out int64
}

// ask sends one question. Services that are busy get a second chance.
func (c *aiClient) ask(ctx context.Context, msgs []message) (answer, error) {
	for try := 0; ; try++ {
		a, again, err := c.once(ctx, msgs)
		if err == nil || !again || try == 2 {
			return a, err
		}
		select {
		case <-ctx.Done():
			return a, ctx.Err()
		case <-time.After(c.wait * time.Duration(try+1)):
		}
	}
}

func (c *aiClient) once(ctx context.Context, msgs []message) (a answer, again bool, err error) {
	body := map[string]any{"model": c.cfg.Model, "messages": msgs}
	plain := c.plain.Load()
	if !plain {
		body["response_format"] = map[string]string{"type": "json_object"}
	}
	b, err := json.Marshal(body)
	if err != nil {
		return a, false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.BaseURL+"/chat/completions", bytes.NewReader(b))
	if err != nil {
		return a, false, refuse("ai_failed", "the address of the model is not valid")
	}
	req.Header.Set("Content-Type", "application/json")
	if c.cfg.Key != "" {
		req.Header.Set("Authorization", "Bearer "+c.cfg.Key)
	}
	res, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return a, false, ctx.Err()
		}
		return a, true, refuse("ai_failed", "the model cannot be reached: "+c.hide(err.Error()))
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return a, true, refuse("ai_failed", "the model's answer was cut off")
	}
	if res.StatusCode != http.StatusOK {
		msg := c.hide(errorText(raw))
		low := strings.ToLower(msg)
		switch {
		case res.StatusCode == http.StatusBadRequest && !plain && strings.Contains(low, "response_format"):
			c.plain.Store(true)
			return c.once(ctx, msgs)
		case res.StatusCode == http.StatusUnauthorized, res.StatusCode == http.StatusForbidden:
			return a, false, refuse("ai_auth", "the service refused the API key: "+msg)
		case strings.Contains(low, "quota") || strings.Contains(low, "billing") || strings.Contains(low, "balance"):
			return a, false, refuse("ai_quota", "the account with the service has no credit left: "+msg)
		case res.StatusCode == http.StatusNotFound:
			return a, false, refuse("ai_model", "the service does not know this model or address: "+msg)
		case res.StatusCode == http.StatusTooManyRequests, res.StatusCode >= 500:
			return a, true, refuse("ai_busy", "the service is busy: "+msg)
		case res.StatusCode < 500 && hasPicture(msgs):
			return a, false, refuse("ai_no_vision", "the model did not accept a picture: "+msg)
		}
		return a, false, refuse("ai_failed", fmt.Sprintf("the service answered %d: %s", res.StatusCode, msg))
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
				Refusal string `json:"refusal"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			In  int64 `json:"prompt_tokens"`
			Out int64 `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || len(out.Choices) == 0 {
		return a, false, refuse("ai_failed", "the service's answer is not in the OpenAI format; check the address")
	}
	ch := out.Choices[0]
	a = answer{Text: ch.Message.Content, Cut: ch.FinishReason == "length", In: out.Usage.In, Out: out.Usage.Out}
	if a.In == 0 { // some services do not count: about four bytes a token
		a.In, a.Out = int64(len(b)/4), int64(len(a.Text)/4)
	}
	return a, false, nil
}

func (c *aiClient) hide(s string) string {
	if c.cfg.Key != "" {
		s = strings.ReplaceAll(s, c.cfg.Key, "***")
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

func hasPicture(msgs []message) bool {
	for _, m := range msgs {
		if ps, ok := m.Content.([]part); ok {
			for _, p := range ps {
				if p.ImageURL != nil {
					return true
				}
			}
		}
	}
	return false
}

// decode reads the JSON object of an answer, also when the model wrapped it
// in a code block or a sentence.
func decode(s string, v any) error {
	if !utf8.ValidString(s) {
		return fmt.Errorf("not text")
	}
	i, j := strings.IndexByte(s, '{'), strings.LastIndexByte(s, '}')
	if i < 0 || j < i {
		return fmt.Errorf("no JSON object")
	}
	return json.Unmarshal([]byte(s[i:j+1]), v)
}

// TestResult is what the connection test found.
type TestResult struct {
	Model  string `json:"model"`
	Vision bool   `json:"vision"`
	Millis int64  `json:"millis"`
}

// test asks the model to read a number, once as text and once as a picture.
func (c *aiClient) test(ctx context.Context, spend func(answer)) (TestResult, error) {
	out := TestResult{Model: c.cfg.Model}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	number := fmt.Sprintf("%04d", 1000+rand.IntN(9000))
	try := func(p ...part) (bool, error) {
		p = append([]part{text(`Reply with a JSON object {"number":"..."} holding the four-digit number given here.`)}, p...)
		a, err := c.ask(ctx, []message{{Role: "user", Content: p}})
		if err != nil {
			return false, err
		}
		spend(a)
		return strings.Contains(a.Text, number), nil
	}
	start := time.Now()
	ok, err := try(text("The number is " + number))
	if err != nil {
		return out, err
	}
	if !ok {
		return out, refuse("ai_bad_answer", "the model answered, but not what was asked")
	}
	out.Millis = time.Since(start).Milliseconds()
	number = fmt.Sprintf("%04d", 1000+rand.IntN(9000))
	img, err := digits(number)
	if err != nil {
		return out, err
	}
	out.Vision, err = try(picture("image/png", img))
	if err != nil {
		// Only the picture failed: the model reads text.
		out.Vision = false
	}
	return out, nil
}

// digits draws a number in seven segments.
func digits(s string) ([]byte, error) {
	const w, h, t, gap = 60, 110, 12, 30
	img := image.NewGray(image.Rect(0, 0, (w+gap)*len(s)+gap, h+2*gap))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	segments := [10]string{"abcdef", "bc", "abged", "abgcd", "fgbc", "afgcd", "afgedc", "abc", "abcdefg", "abcdfg"}
	for i, r := range s {
		x := gap + i*(w+gap)
		at := map[rune]image.Rectangle{
			'a': image.Rect(0, 0, w, t), 'g': image.Rect(0, (h-t)/2, w, (h+t)/2), 'd': image.Rect(0, h-t, w, h),
			'f': image.Rect(0, 0, t, h/2), 'b': image.Rect(w-t, 0, w, h/2), 'e': image.Rect(0, h/2, t, h), 'c': image.Rect(w-t, h/2, w, h),
		}
		for _, seg := range segments[r-'0'] {
			draw.Draw(img, at[seg].Add(image.Pt(x, gap)), image.NewUniform(color.Black), image.Point{}, draw.Src)
		}
	}
	var b bytes.Buffer
	err := png.Encode(&b, img)
	return b.Bytes(), err
}
