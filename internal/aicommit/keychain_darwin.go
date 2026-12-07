//go:build darwin

package aicommit

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const (
	keychainTimeout = 10 * time.Second
	encodedPrefix   = "v1:"
)

// keychainNotFound is `security`'s exit status for "the item could not be found".
const keychainNotFound = 44

// Keychain is the macOS login Keychain, reached through /usr/bin/security. The
// key never appears in an argument list (other processes can read those): Set
// feeds `security -i` through standard input (the key hex-encoded), and Get
// reads the answer from standard output.
type Keychain struct {
	// Service overrides KeychainService (tests file their keys elsewhere).
	Service string
}

// NewKeychain is the Keychain under the app's service name.
func NewKeychain() *Keychain { return &Keychain{} }

func (k *Keychain) service() string {
	if k.Service != "" {
		return k.Service
	}
	return KeychainService
}

func security(ctx context.Context, stdin string, args ...string) ([]byte, int, error) {
	ctx, cancel := context.WithTimeout(ctx, keychainTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/security", args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return out.Bytes(), exit.ExitCode(), fmt.Errorf("security: %s", strings.TrimSpace(errOut.String()))
	}
	return out.Bytes(), 0, err
}

func (k *Keychain) Get(account string) (string, error) {
	out, code, err := security(context.Background(), "", "find-generic-password", "-s", k.service(), "-a", account, "-w")
	if code == keychainNotFound {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	stored := strings.TrimRight(string(out), "\r\n")
	if raw, ok := strings.CutPrefix(stored, encodedPrefix); ok {
		if b, err := hex.DecodeString(raw); err == nil {
			return string(b), nil
		}
	}
	return stored, nil // an item someone added by hand
}

// quoteForSecurity quotes s for `security -i`, whose command lines follow
// shell-like quoting; a control character cannot be quoted safely and is refused.
func quoteForSecurity(s string) (string, error) {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return "", errors.New("the key holds a control character")
		}
	}
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`, nil
}

func (k *Keychain) Set(account, key string) error {
	if strings.TrimSpace(key) == "" {
		return errors.New("the key is empty")
	}
	for _, r := range key {
		if r < 0x20 || r == 0x7f {
			return errors.New("the key holds a control character")
		}
	}
	qAccount, err := quoteForSecurity(account)
	if err != nil {
		return err
	}
	qService, err := quoteForSecurity(k.service())
	if err != nil {
		return err
	}
	// The key is filed as "v1:" and its hex: plain ASCII, so there is no
	// quoting to get wrong, and `security -w` (which prints a password with
	// any other character as hex) always answers with what was stored.
	cmd := fmt.Sprintf("add-generic-password -U -s %s -a %s -l %s -w %s\n", qService, qAccount, qService, encodedPrefix+hex.EncodeToString([]byte(key)))
	// `security -i` reports a failed command on stderr but may still exit 0,
	// so the answer is read back.
	_, _, _ = security(context.Background(), cmd, "-i")
	if got, err := k.Get(account); err != nil || got != key {
		return errors.New("could not save the key to the Keychain")
	}
	return nil
}

func (k *Keychain) Delete(account string) error {
	_, code, err := security(context.Background(), "", "delete-generic-password", "-s", k.service(), "-a", account)
	if code == keychainNotFound {
		return nil
	}
	return err
}
