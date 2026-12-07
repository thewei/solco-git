package aicommit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	requestTimeout = 90 * time.Second
	maxReplyBytes  = 1 << 20
)

// Client talks to an OpenAI-compatible /chat/completions endpoint. The zero
// value is ready; tests give it their own http.Client.
type Client struct {
	HTTP *http.Client
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{
		Timeout: requestTimeout,
		// The key rides in a header: never follow a redirect to another host
		// or from https down to http.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			first := via[0].URL
			if req.URL.Host != first.Host || (first.Scheme == "https" && req.URL.Scheme != "https") {
				return errors.New("refusing to follow a redirect to another host")
			}
			if len(via) >= 3 {
				return errors.New("too many redirects")
			}
			return nil
		},
	}
}

type chatRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
	Stream   bool      `json:"stream"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
	Message string `json:"message"`
}

// chat sends one request and returns the reply text.
func (c *Client) chat(ctx context.Context, cfg Config, key string, msgs []Message) (string, error) {
	if err := ValidEndpoint(cfg.Endpoint); err != nil {
		return "", err
	}
	body, err := json.Marshal(chatRequest{Model: cfg.Model, Messages: msgs})
	if err != nil {
		return "", err
	}
	url := NormalizeEndpoint(cfg.Endpoint) + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", &RequestError{Host: cfg.Host(), Err: err}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", &RequestError{Host: cfg.Host(), Err: scrub(err, key)}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxReplyBytes))
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", &RequestError{Host: cfg.Host(), Err: scrub(err, key)}
	}
	var out chatResponse
	_ = json.Unmarshal(raw, &out)
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		detail := out.Message
		if out.Error != nil && out.Error.Message != "" {
			detail = out.Error.Message
		}
		return "", &RequestError{Host: cfg.Host(), Status: resp.StatusCode, Detail: clip(scrubText(detail, key), 200)}
	}
	if len(out.Choices) == 0 {
		return "", &RequestError{Host: cfg.Host(), Status: resp.StatusCode, Detail: "the reply had no choices"}
	}
	return out.Choices[0].Message.Content, nil
}

// Generate asks the endpoint for a commit message.
func (c *Client) Generate(ctx context.Context, cfg Config, key string, msgs []Message) (Draft, error) {
	reply, err := c.chat(ctx, cfg, key, msgs)
	if err != nil {
		return Draft{}, err
	}
	return ParseDraft(reply)
}

// Test makes the smallest request there is and reports how long the endpoint
// took: it proves the URL, the key and the model name, and sends no code.
func (c *Client) Test(ctx context.Context, cfg Config, key string) (time.Duration, error) {
	start := time.Now()
	_, err := c.chat(ctx, cfg, key, []Message{{Role: "user", Content: "Reply with the single word OK."}})
	return time.Since(start), err
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len([]rune(s)) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}

// scrub keeps a key out of an error that echoes the request.
func scrub(err error, key string) error {
	if key == "" {
		return err
	}
	return errors.New(scrubText(err.Error(), key))
}

func scrubText(s, key string) string {
	if key == "" {
		return s
	}
	return strings.ReplaceAll(s, key, "…")
}

// Reason is what kind of failure it was, so the interface can say it in the
// user's language.
type Reason int

const (
	ReasonOther       Reason = iota // Text is the cause as the system wrote it
	ReasonCancelled                 // the user pressed Stop
	ReasonTimeout                   // the request ran out of time
	ReasonRejected                  // 401 / 403: the key was refused
	ReasonNotFound                  // 404: the endpoint or the model is not there
	ReasonRateLimited               // 429
	ReasonStatus                    // another HTTP status; Text is the provider's own words, if any
	ReasonNoKey                     // the Keychain has no key for the endpoint
	ReasonBadEndpoint               // the endpoint is not a URL
	ReasonInsecure                  // plain http to another machine
)

// Failure is a request's failure, classified.
type Failure struct {
	Reason Reason
	Status int    // the HTTP status, when there was one
	Text   string // the provider's message or the system's cause (ReasonStatus, ReasonOther)
}

// Classify sorts a failure into a Reason.
func Classify(err error) Failure {
	switch {
	case err == nil, errors.Is(err, context.Canceled):
		return Failure{Reason: ReasonCancelled}
	case errors.Is(err, context.DeadlineExceeded):
		return Failure{Reason: ReasonTimeout}
	case errors.Is(err, ErrNotFound):
		return Failure{Reason: ReasonNoKey, Text: err.Error()}
	case errors.Is(err, errInvalidEndpoint):
		return Failure{Reason: ReasonBadEndpoint, Text: err.Error()}
	case errors.Is(err, errInsecureEndpoint):
		return Failure{Reason: ReasonInsecure, Text: err.Error()}
	}
	var re *RequestError
	if errors.As(err, &re) {
		switch {
		case re.Status == http.StatusUnauthorized || re.Status == http.StatusForbidden:
			return Failure{Reason: ReasonRejected, Status: re.Status}
		case re.Status == http.StatusNotFound:
			return Failure{Reason: ReasonNotFound, Status: re.Status}
		case re.Status == http.StatusTooManyRequests:
			return Failure{Reason: ReasonRateLimited, Status: re.Status}
		case re.Status != 0:
			return Failure{Reason: ReasonStatus, Status: re.Status, Text: re.Detail}
		case re.Err != nil:
			return Failure{Reason: ReasonOther, Text: clip(re.Err.Error(), 160)}
		}
	}
	return Failure{Reason: ReasonOther, Text: clip(err.Error(), 160)}
}

// Describe is a failure in one line, in English: what happened. Cancellation
// (the user pressed Stop) is "". The interface words a Failure itself, in the
// app's language; this is for logs and tests.
func Describe(err error) string {
	f := Classify(err)
	switch f.Reason {
	case ReasonCancelled:
		return ""
	case ReasonTimeout:
		return "The request timed out."
	case ReasonRejected:
		return fmt.Sprintf("%d · the key was rejected.", f.Status)
	case ReasonNotFound:
		return "404 · the endpoint or the model was not found."
	case ReasonRateLimited:
		return "429 · too many requests; try again in a moment."
	case ReasonStatus:
		if f.Text != "" {
			return fmt.Sprintf("%d · %s", f.Status, f.Text)
		}
		return fmt.Sprintf("%d", f.Status)
	}
	return f.Text
}
