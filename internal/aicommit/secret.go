package aicommit

import "sync"

// Secrets keeps API keys. The real one is the macOS Keychain; tests use
// MemorySecrets. A key is stored per endpoint account (Config.Account()).
type Secrets interface {
	// Get returns the key, or ErrNotFound.
	Get(account string) (string, error)
	Set(account, key string) error
	// Delete forgets the key; forgetting one that is not there is not an error.
	Delete(account string) error
}

// KeychainService is the Keychain "service" every key is filed under.
const KeychainService = "com.thewei.solco-git.ai"

// MemorySecrets is a Secrets held in memory, for tests.
type MemorySecrets struct {
	mu sync.Mutex
	m  map[string]string
}

func (s *MemorySecrets) Get(account string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if k, ok := s.m[account]; ok {
		return k, nil
	}
	return "", ErrNotFound
}

func (s *MemorySecrets) Set(account, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m == nil {
		s.m = map[string]string{}
	}
	s.m[account] = key
	return nil
}

func (s *MemorySecrets) Delete(account string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, account)
	return nil
}
