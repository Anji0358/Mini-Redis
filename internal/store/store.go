package store

import (
	"sync"
	"time"
)

type Store struct {
	data      map[string]string
	deadlines map[string]time.Time
	now       func() time.Time
	mu        sync.Mutex
}

func NewStore() *Store {
	return newStoreWithClock(time.Now)
}

func newStoreWithClock(clock func() time.Time) *Store {
	newData := make(map[string]string)
	newDeadlines := make(map[string]time.Time)
	return &Store{
		data:      newData,
		deadlines: newDeadlines,
		now:       clock,
	}
}

func (s *Store) Set(key, value string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[key] = value
	delete(s.deadlines, key)
}

func (s *Store) Get(key string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.getLocked(key)
	return v, ok
}

func (s *Store) getLocked(key string) (string, bool) {
	deadline, hasdeadline := s.deadlines[key]
	if hasdeadline && !s.now().Before(deadline) {
		delete(s.data, key)
		delete(s.deadlines, key)
		return "", false
	}
	v, ok := s.data[key]
	return v, ok
}

func (s *Store) Del(keys ...string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	var count int
	for _, key := range keys {
		_, ok := s.getLocked(key)
		delete(s.data, key)
		delete(s.deadlines, key)
		if ok {
			count++
		}
	}
	return count
}

func (s *Store) Expire(key string, ttl time.Duration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, ok := s.getLocked(key)
	if !ok {
		return false
	}

	if ttl <= 0 {
		delete(s.data, key)
		delete(s.deadlines, key)
		return true
	}

	s.deadlines[key] = s.now().Add(ttl)
	return true
}

func (s *Store) TTL(key string) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.data[key]
	if !ok {
		return -2
	}

	deadline, ok := s.deadlines[key]
	if !ok {
		return -1
	}

	remaining := deadline.Sub(s.now())
	if remaining <= 0 {
		delete(s.data, key)
		delete(s.deadlines, key)
		return -2
	}
	return int64(remaining / time.Second)
}
