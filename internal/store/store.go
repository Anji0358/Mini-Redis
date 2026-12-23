package store

import (
	"time"
)

type store struct {
	data map[string]entry
}

type entry struct {
	value  string
	expire time.Time
}

func NewStore() *store {
	return &store{
		data: make(map[string]entry),
	}
}

func (s *store) Set(key string, value string) {
	s.data[key] = entry{value: value}
}

func (s *store) Get(key string) (value string, ok bool) {
	entry, ok := s.data[key]
	value = entry.value
	return value, ok
}

func (s *store) Expire(key string, seconds int64, now time.Time) bool {
	entry := s.data[key]
	entry.expire = now.Add(time.Duration(seconds) * time.Second)
	s.data[key] = entry
	return true
}

func (s *store) TTL(key string, now time.Time) int64 {
	entry := s.data[key]
	expiresAt := entry.expire
	duration := expiresAt.Sub(now)
	seconds := duration / time.Second
	return int64(seconds)
}
