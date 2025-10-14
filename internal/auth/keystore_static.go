package auth

import (
	"context"
	"errors"
	"sync"
)

// MapKeyStore is an in-memory keystore keyed by kid.
type MapKeyStore struct {
	mu   sync.RWMutex
	keys map[string]any
}

func NewMapKeyStore() *MapKeyStore { return &MapKeyStore{keys: make(map[string]any)} }

func (m *MapKeyStore) Put(kid string, pub any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.keys[kid] = pub
}

func (m *MapKeyStore) GetPublicKey(ctx context.Context, kid string) (any, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	k, ok := m.keys[kid]
	if !ok {
		return nil, errors.New("unknown kid")
	}
	return k, nil
}

func (m *MapKeyStore) Ready(ctx context.Context) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.keys) > 0
}
