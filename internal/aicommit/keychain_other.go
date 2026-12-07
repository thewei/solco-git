//go:build !darwin

package aicommit

// Keychain has no home outside macOS: every call says so.
type Keychain struct{ Service string }

// NewKeychain is a Keychain that is not there.
func NewKeychain() *Keychain { return &Keychain{} }

func (*Keychain) Get(string) (string, error) { return "", ErrUnsupported }
func (*Keychain) Set(string, string) error   { return ErrUnsupported }
func (*Keychain) Delete(string) error        { return nil }
