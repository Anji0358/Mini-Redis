package store

import (
	"testing"
	"time"
)

func TestStoreSetAndGet(t *testing.T) {
	store := NewStore()
	inputKey := "name"
	inputValue := "Alice"
	store.Set(inputKey, inputValue)
	got, ok := store.Get(inputKey)
	if got != inputValue || !ok {
		t.Fatalf("got: %q, want: %q, ok: %v", got, inputValue, ok)
	}
}

func TestStoreGetMissingKey(t *testing.T) {
	store := NewStore()
	inputKey := "missing"
	_, ok := store.Get(inputKey)
	if ok {
		t.Fatalf("ok: %v", ok)
	}
}

func TestStoreGetEmptyValue(t *testing.T) {
	store := NewStore()
	inputKey := "empty"
	inputValue := ""
	store.Set(inputKey, inputValue)
	got, ok := store.Get(inputKey)
	if got != inputValue || !ok {
		t.Fatalf("got: %q, want: %q, ok: %v", got, inputValue, ok)
	}
}

func TestStoreExpire(t *testing.T) {
	store := NewStore()
	inputKey := "name"
	inputValue := "Alice"
	store.Set(inputKey, inputValue)
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	duration := int64(10)
	ok := store.Expire(inputKey, duration, now)
	got := store.TTL(inputKey, now)
	if !ok || got != duration {
		t.Fatalf("ok: %v, got: %d", ok, got)
	}
}
