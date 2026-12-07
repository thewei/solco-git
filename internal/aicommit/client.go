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

// Describe is a failure in one line the interface can show: what happened and
// that nothing changed. Cancellation (the user pressed Stop) is "".
func Describe(err error) string {
	switch {
	case err == nil, errors.Is(err, context.Canceled):
		return ""
	case errors.Is(err, context.DeadlineExceeded):
		return "The request timed out."
	}
	var re *RequestError
	if errors.As(err, &re) {
		switch {
		case re.Status == http.StatusUnauthorized || re.Status == http.StatusForbidden:
			return fmt.Sprintf("%d · the key was rejected.", re.Status)
		case re.Status == http.StatusNotFound:
			return "404 · the endpoint or the model was not found."
		case re.Status == http.StatusTooManyRequests:
			return "429 · too many requests; try again in a moment."
		case re.Status != 0 && re.Detail != "":
			return fmt.Sprintf("%d · %s", re.Status, re.Detail)
		case re.Status != 0:
			return fmt.Sprintf("%d", re.Status)
		case re.Err != nil:
			return clip(re.Err.Error(), 160)
		}
	}
	return clip(err.Error(), 160)
}
