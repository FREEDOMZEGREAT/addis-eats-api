package auth

import (
	"errors"
	"sync"
	"time"
)

type MemoryRefreshTokenStore struct {
	mu      sync.Mutex
	records map[string]RefreshRecord
}

func NewMemoryRefreshTokenStore() *MemoryRefreshTokenStore {
	return &MemoryRefreshTokenStore{records: make(map[string]RefreshRecord)}
}

func (s *MemoryRefreshTokenStore) Create(hash string, record RefreshRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, existing := range s.records {
		if !existing.ExpiresAt.After(time.Now()) {
			delete(s.records, key)
		}
	}
	if _, exists := s.records[hash]; exists {
		return errors.New("refresh token already exists")
	}
	s.records[hash] = record
	return nil
}

func (s *MemoryRefreshTokenStore) Consume(hash string, now time.Time) (RefreshRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record, ok := s.records[hash]
	delete(s.records, hash)
	if !ok || !record.ExpiresAt.After(now) {
		return RefreshRecord{}, ErrInvalidToken
	}
	return record, nil
}
