package store

import "time"

type Store struct {
	data map[string]entry
	now  func() time.Time
}

type entry struct {
	value     string
	expiresAt time.Time
}

func NewStore() *Store {
	return NewStoreWithClock(time.Now)
}

func NewStoreWithClock(now func() time.Time) *Store {
	return &Store{
		data: make(map[string]entry),
		now:  now,
	}
}

func (s *Store) Set(key string, value string) {
	_, ok := s.data[key]

	if ok {
		delete(s.data, key)
	}

	s.data[key] = entry{value: value}
}

func (s *Store) Get(key string) (string, bool) {
	item, ok := s.data[key]
	if !ok {
		return "", false
	}

	if !item.expiresAt.IsZero() && !s.now().Before(item.expiresAt) {
		delete(s.data, key)
		return "", false
	}

	return item.value, ok
}

func (s *Store) Del(keys ...string) int {
	counts := 0

	now := s.now()

	for _, key := range keys {
		item, exsists := s.data[key]

		if !exsists {
			continue
		}

		if !item.expiresAt.IsZero() && !now.Before(item.expiresAt) {
			delete(s.data, key)
			continue
		}

		delete(s.data, key)
		counts++
	}

	return counts
}

func (s *Store) Expire(key string, seconds int64) bool {
	item, exists := s.data[key]

	if !exists {
		return false
	}

	now := s.now()

	if !item.expiresAt.IsZero() && !now.Before(item.expiresAt) {
		delete(s.data, key)
		return false
	}

	if seconds <= 0 {
		delete(s.data, key)
		return true
	}

	item.expiresAt = now.Add(time.Duration(seconds) * time.Second)
	s.data[key] = item
	return true
}

func (s *Store) TTL(key string) int64 {
	item, exists := s.data[key]

	if !exists {
		return -2
	}

	if item.expiresAt.IsZero() {
		return -1
	}

	remaining := item.expiresAt.Sub(s.now())

	if int64(remaining) <= 0 {
		delete(s.data, key)

		return -2
	}

	return int64(remaining / time.Second)
}
