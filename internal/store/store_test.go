package store

import (
	"testing"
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
