// Package aicommit drafts a commit message from the reviewed changes through
// any OpenAI-compatible endpoint (2026-12-07 UI v2). It is the one place code
// leaves the machine, so everything it does is bounded and visible: Build
// decides exactly what is sent (and what is left out), the sheet shows it
// before the first request, the client talks only HTTPS (or loopback), and the
// key lives in the macOS Keychain, never in settings, logs or commits.
//
// [INPUT]: a gitworkbench.ChangesSnapshot, the user's settings.AISettings, the last commit subjects.
// [OUTPUT]: Config (the settings resolved to defaults), Payload (what is sent: files, left-out names, examples, size), Messages (the chat request), Client (Generate / Test), ParseDraft, Secrets (Keychain).
// [POS]: no UI and no Git of its own; nativeui draws it, gitworkbench supplies the snapshot.
package aicommit

import (
	"net/url"
	"strings"

	"github.com/thewei/solco-git/internal/settings"
)

// Scopes of what is sent.
const (
	ScopeNames  = "names"
	ScopeStaged = "staged"
	ScopeAll    = "all"
)

// Formats of the message.
const (
	FormatConventional = "conventional"
	FormatPlain        = "plain"
	FormatRules        = "rules"
)

// MaxPayloadBytes is the most one request carries; a change past it is
// summarised by file instead of cut off mid-diff.
const MaxPayloadBytes = 16 << 10

// ExampleSubjects is how many recent subjects ride along as style examples.
const ExampleSubjects = 5

// Preset is a provider whose endpoint and a sensible model are filled in.
type Preset struct {
	ID, Name, Endpoint, Model string
	// NeedsKey is false for a local server that takes no key.
	NeedsKey bool
}

// Presets are the providers the settings page offers; "custom" is any other
// OpenAI-compatible base URL.
var Presets = []Preset{
	{ID: "openai", Name: "OpenAI", Endpoint: "https://api.openai.com/v1", Model: "gpt-4.1-mini", NeedsKey: true},
	{ID: "deepseek", Name: "DeepSeek", Endpoint: "https://api.deepseek.com/v1", Model: "deepseek-chat", NeedsKey: true},
	{ID: "openrouter", Name: "OpenRouter", Endpoint: "https://openrouter.ai/api/v1", Model: "openai/gpt-4.1-mini", NeedsKey: true},
	{ID: "ollama", Name: "Ollama (local)", Endpoint: "http://localhost:11434/v1", Model: "qwen2.5-coder", NeedsKey: false},
	{ID: "custom", Name: "Custom", NeedsKey: true},
}

// PresetByID finds a preset; an unknown id is "openai".
func PresetByID(id string) Preset {
	for _, p := range Presets {
		if p.ID == id {
			return p
		}
	}
	return Presets[0]
}

// DefaultExcludes are the name patterns left out unless the user edits the
// list. The built-in sensitive-path rules (keys, credentials, .ssh …) apply on
// top whatever the list says.
func DefaultExcludes() []string { return []string{".env*", "*.pem", "id_*", "*secret*"} }

// Config is settings.AISettings with every default resolved.
type Config struct {
	Enabled      bool
	Preset       string
	Endpoint     string
	Model        string
	Scope        string
	Excludes     []string
	Format       string
	Language     string // "" follows the app language (the caller resolves it)
	Body         bool
	Examples     bool
	Rules        string
	PreviewFirst bool
	NeedsKey     bool
}

// FromSettings resolves the stored options.
func FromSettings(s settings.AISettings) Config {
	preset := PresetByID(s.Preset)
	c := Config{
		Enabled:      s.Enabled,
		Preset:       preset.ID,
		Endpoint:     strings.TrimSpace(s.Endpoint),
		Model:        strings.TrimSpace(s.Model),
		Scope:        s.Scope,
		Excludes:     s.Excludes,
		Format:       s.Format,
		Language:     s.Language,
		Body:         !s.NoBody,
		Examples:     !s.NoExamples,
		Rules:        strings.TrimSpace(s.Rules),
		PreviewFirst: !s.NoPreviewFirst,
		NeedsKey:     preset.NeedsKey,
	}
	if c.Endpoint == "" {
		c.Endpoint = preset.Endpoint
	}
	if c.Model == "" {
		c.Model = preset.Model
	}
	switch c.Scope {
	case ScopeNames, ScopeStaged, ScopeAll:
	default:
		c.Scope = ScopeStaged
	}
	switch c.Format {
	case FormatConventional, FormatPlain, FormatRules:
	default:
		c.Format = FormatConventional
	}
	if c.Excludes == nil {
		c.Excludes = DefaultExcludes()
	}
	return c
}

// Account is the Keychain account the key is kept under: one key per endpoint,
// so switching provider never sends one provider's key to another.
func (c Config) Account() string { return NormalizeEndpoint(c.Endpoint) }

// Host is the endpoint's host, what the interface says the request goes to.
func (c Config) Host() string {
	u, err := url.Parse(c.Endpoint)
	if err != nil || u.Host == "" {
		return c.Endpoint
	}
	return u.Host
}

// Ready reports whether a request can be made: the feature is on and an
// endpoint, a model and (when the provider wants one) a key are set. hasKey is
// whether the Keychain holds a key for Account().
func (c Config) Ready(hasKey bool) bool {
	if !c.Enabled || c.Endpoint == "" || c.Model == "" {
		return false
	}
	return hasKey || !c.NeedsKey
}

// NormalizeEndpoint trims spaces and trailing slashes, so one endpoint is one
// Keychain account however it was typed.
func NormalizeEndpoint(endpoint string) string {
	return strings.TrimRight(strings.TrimSpace(endpoint), "/")
}

// ValidEndpoint reports whether endpoint may carry a key: HTTPS, or plain HTTP
// to this machine only (a local model server). Anything else would send the
// key and the code in the clear.
func ValidEndpoint(endpoint string) error {
	u, err := url.Parse(NormalizeEndpoint(endpoint))
	if err != nil || u.Host == "" {
		return errInvalidEndpoint
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		if isLoopback(u.Hostname()) {
			return nil
		}
		return errInsecureEndpoint
	}
	return errInvalidEndpoint
}

func isLoopback(host string) bool {
	switch strings.ToLower(host) {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}
