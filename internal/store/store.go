package store

import "time"

type Store struct {
	data map[string]entry
}

type entry struct {
	value     string
	expiresAt time.Time
}

func NewStore() *Store {
	return &Store{
		data: make(map[string]entry),
	}
}

func (s *Store) Set(key string, value string) {
	s.data[key] = entry{value: value}
}

func (s *Store) Get(key string) (string, bool) {
	item, ok := s.data[key]
	return item.value, ok
}

func (s *Store) Expire(key string, seconds int64, now time.Time) bool {
	item := s.data[key]
	item.expiresAt = now.Add(time.Duration(seconds) * time.Second)
	s.data[key] = item
	return true
}

func (s *Store) TTL(key string, now time.Time) int64 {
	item := s.data[key]
	remaining := item.expiresAt.Sub(now)
	return int64(remaining / time.Second)
}
