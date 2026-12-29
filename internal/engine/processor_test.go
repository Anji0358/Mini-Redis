package engine

import (
	"strings"
	"testing"
	"time"

	"example.com/mini-redis/internal/reply"
	"example.com/mini-redis/internal/store"
)

func TestProcessPing(t *testing.T) {
	input := []string{"PING"}
	processor := Processor{}
	got := processor.Process(input)

	if got.Kind() != reply.SimpleString || got.Value() != "PONG" {
		t.Fatalf("Kind() = %v, want %v, Value() = %v, want = %v", got.Kind(), reply.SimpleString, got.Value(), "PONG")
	}
}

func TestProcessPingWithMessage(t *testing.T) {
	tests := []struct {
		name  string
		input []string
	}{
		{name: "normal", input: []string{"PING", "Hello"}},
		{name: "empty", input: []string{"PING", ""}},
	}

	processor := Processor{}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := processor.Process(tt.input)
			if got.Kind() != reply.BulkString || got.Value() != tt.input[1] {
				t.Fatalf("Kind() = %v, want %v, Value() = %v, want = %v", got.Kind(), reply.BulkString, got.Value(), tt.input[1])
			}
		})
	}
}

func TestProcessPingWithTooManyArguments(t *testing.T) {
	input := []string{"PING", "a", "b"}
	processor := Processor{}
	got := processor.Process(input)
	if got.Kind() != reply.Error || got.Value() != "wrong number of arguments" {
		t.Fatalf("Kind() = %v, want %v, Value() = %v, want = %v", got.Kind(), reply.Error, got.Value(), "wrong number of arguments")
	}
}

func TestProcessUnknownCommand(t *testing.T) {
	input := []string{"UNKNOWN"}
	processor := Processor{}
	got := processor.Process(input)
	if got.Kind() != reply.Error || got.Value() != "unknown command" {
		t.Fatalf("Kind() = %v, want %v, Value() = %v, want = %v", got.Kind(), reply.Error, got.Value(), "unknown command")
	}
}

func TestProcessSetAndGet(t *testing.T) {
	input := []string{"SET", "name", "Alice"}
	store := store.NewStore()
	processor := NewProcessor(store)

	got := processor.Process(input)
	if got.Kind() != reply.SimpleString || got.Value() != "OK" {
		t.Fatalf("Kind() = %v, want %v, Value() = %v, want = %v", got.Kind(), reply.SimpleString, got.Value(), "OK")
	}

	input = []string{"GET", "name"}
	got = processor.Process(input)
	if got.Kind() != reply.BulkString || got.Value() != "Alice" {
		t.Fatalf("Kind() = %v, want %v, Value() = %v, want = %v", got.Kind(), reply.BulkString, got.Value(), "Alice")
	}
}

func TestProcessDel(t *testing.T) {
	input := []string{"DEL", "a", "b", "a"}
	store := store.NewStore()
	store.Set("a", "apple")
	processor := NewProcessor(store)
	got := processor.Process(input)
	if got.Kind() != reply.KindInteger || got.IntegerValue() != 1 {
		t.Fatalf("Kind() = %v, want %v, Value() = %v, want = %v", got.Kind(), reply.KindInteger, got.IntegerValue(), 1)
	}
}

func TestProcessDelWithOversizedKeyDeletesNothing(t *testing.T) {
	s := store.NewStore()
	s.Set("a", "apple")
	processor := NewProcessor(s)
	oversizedKey := strings.Repeat("x", 1025)
	got := processor.Process([]string{"DEL", "a", oversizedKey})

	if got.Kind() != reply.Error {
		t.Errorf("Kind() = %v, want %v", got.Kind(), reply.Error)
	}
	if got.Value() != "key or value too large" {
		t.Errorf("Value() = %q, want %q", got.Value(), "key or value too large")
	}

	if value, exists := s.Get("a"); !exists || value != "apple" {
		t.Errorf("Get(a) = %q, exists = %v; want %q, true", value, exists, "apple")
	}
}

func TestProcessExpire(t *testing.T) {
	input := []string{"EXPIRE", "name", "10"}
	s := store.NewStore()
	s.Set("name", "Alice")
	processor := NewProcessor(s)
	got := processor.Process(input)
	if got.Kind() != reply.KindInteger {
		t.Errorf("Kind() = %v, want %v", got.Kind(), reply.KindInteger)
	}
	if got.IntegerValue() != 1 {
		t.Errorf("Value() = %d, want %d", got.IntegerValue(), 1)
	}
}

func TestProcessTTL(t *testing.T) {
	input := []string{"TTL", "name"}
	start := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	now := start

	clock := func() time.Time {
		return now
	}
	store := store.NewStoreWithClock(clock)
	store.Set("name", "Alice")
	store.Expire("name", 10)

	processor := NewProcessor(store)
	now = now.Add(3 * time.Second)
	got := processor.Process(input)
	if got.Kind() != reply.KindInteger {
		t.Errorf("Kind() = %v, want %v", got.Kind(), reply.KindInteger)
	}
	if got.IntegerValue() != 7 {
		t.Errorf("Value() = %d, want %d", got.IntegerValue(), 7)
	}
}

func TestProcessExpireAboveLimitKeepsExistingTTL(t *testing.T) {
	input := []string{"EXPIRE", "name", "9223372037"}
	start := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	now := start

	clock := func() time.Time {
		return now
	}
	store := store.NewStoreWithClock(clock)
	store.Set("name", "Alice")
	store.Expire("name", 10)
	processor := NewProcessor(store)
	now = now.Add(3 * time.Second)

	got := processor.Process([]string{"TTL", "name"})
	if got.Kind() != reply.KindInteger {
		t.Errorf("Kind() = %v, want %v", got.Kind(), reply.KindInteger)
	}
	if got.IntegerValue() != 7 {
		t.Errorf("Value() = %d, want %d", got.IntegerValue(), 7)
	}

	got = processor.Process(input)
	if got.Kind() != reply.Error {
		t.Errorf("Kind = %v, want %v", got.Kind(), reply.Error)
	}

	got = processor.Process([]string{"TTL", "name"})
	if got.Kind() != reply.KindInteger {
		t.Errorf("Kind() = %v, want %v", got.Kind(), reply.KindInteger)
	}
	if got.IntegerValue() != 7 {
		t.Errorf("Value() = %d, want %d", got.IntegerValue(), 7)
	}
}

func TestProcessExpireWithInvalidSecondsKeepsExistingTTL(t *testing.T) {
	input := []string{"EXPIRE", "name", "abc"}
	start := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	now := start

	clock := func() time.Time {
		return now
	}
	s := store.NewStoreWithClock(clock)
	s.Set("name", "Alice")
	s.Expire("name", 10)
	processor := NewProcessor(s)

	got := processor.Process(input)
	if got.Kind() != reply.Error {
		t.Errorf("Kind() = %v, want %v", got.Kind(), reply.Error)
	}
	if got.Value() != "invalid expire time" {
		t.Errorf("Value() = %q, want %q", got.Value(), "invalid expire time")
	}

	got = processor.Process([]string{"TTL", "name"})
	if got.Kind() != reply.KindInteger {
		t.Errorf("Kind() = %v, want %v", got.Kind(), reply.KindInteger)
	}
	if got.IntegerValue() != 10 {
		t.Errorf("Value() = %d, want %d", got.IntegerValue(), 10)
	}
}
