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

func TestProcessExpireAtMaxSeconds(t *testing.T) {
	start := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	now := start
	clock := func() time.Time {
		return now
	}
	s := store.NewStoreWithClock(clock)
	s.Set("name", "Alice")

	processor := NewProcessor(s)
	got := processor.Process([]string{"EXPIRE", "name", "9223372036"})
	if got.Kind() != reply.KindInteger {
		t.Errorf("Kind() = %v, want %v", got.Kind(), reply.KindInteger)
	}
	if got.IntegerValue() != 1 {
		t.Errorf("Value() = %d, want %d", got.IntegerValue(), 1)
	}

	got = processor.Process([]string{"TTL", "name"})
	if got.Kind() != reply.KindInteger {
		t.Errorf("Kind() = %v, want %v", got.Kind(), reply.KindInteger)
	}
	if got.IntegerValue() != 9223372036 {
		t.Errorf("Value() = %d, want %d", got.IntegerValue(), int64(9223372036))
	}
}

func TestProcessExpireWithZeroSec(t *testing.T) {
	s := store.NewStore()
	s.Set("name", "Alice")
	processor := NewProcessor(s)

	got := processor.Process([]string{"EXPIRE", "name", "0"})
	if got.Kind() != reply.KindInteger {
		t.Errorf("Kind() = %v, want %v", got.Kind(), reply.KindInteger)
	}
	if got.IntegerValue() != 1 {
		t.Errorf("Value() = %d, want %d", got.IntegerValue(), 1)
	}

	if _, exsists := s.Get("name"); exsists {
		t.Errorf("cannot delete key")
	}
}

func TestProcessExpireWithNegativeSec(t *testing.T) {
	s := store.NewStore()
	s.Set("name", "Alice")
	processor := NewProcessor(s)

	got := processor.Process([]string{"EXPIRE", "name", "-1"})
	if got.Kind() != reply.KindInteger {
		t.Errorf("Kind() = %v, want %v", got.Kind(), reply.KindInteger)
	}
	if got.IntegerValue() != 1 {
		t.Errorf("Value() = %d, want %d", got.IntegerValue(), 1)
	}

	if _, exsists := s.Get("name"); exsists {
		t.Errorf("cannot delete key")
	}
}

func TestProcessExpireOutsidInt64Range(t *testing.T) {
	start := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	now := start

	clock := func() time.Time {
		return now
	}
	s := store.NewStoreWithClock(clock)
	s.Set("name", "Alice")
	s.Expire("name", 10)
	processor := NewProcessor(s)

	got := processor.Process([]string{"EXPIRE", "name", "9223372036854775808"})
	if got.Kind() != reply.Error {
		t.Errorf("Kind() = %v, want %v", got.Kind(), reply.Error)
	}
	if got.Value() != "invalid expire time" {
		t.Errorf("Value() = %q, want %q", got.Value(), "invalid expire time")
	}

	if remaing := s.TTL("name"); remaing != 10 {
		t.Errorf("remaing: %d", remaing)
	}
}

func TestProcessWithOversizedKey(t *testing.T) {
	tests := []struct {
		name  string
		input []string
	}{
		{name: "get", input: []string{"GET", strings.Repeat("x", 1025)}},
		{name: "expire", input: []string{"EXPIRE", strings.Repeat("x", 1025), "10"}},
		{name: "ttl", input: []string{"TTL", strings.Repeat("x", 1025)}},
	}

	s := store.NewStore()
	processor := NewProcessor(s)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := processor.Process(tt.input)
			if got.Kind() != reply.Error {
				t.Errorf("Kind() = %v, want %v", got.Kind(), reply.Error)
			}
			if got.Value() != "key or value too large" {
				t.Errorf("Value() = %q, want %q", got.Value(), "key or value too large")
			}
		})
	}
}

func TestProcessExpireMissingKey(t *testing.T) {
	s := store.NewStore()
	processor := NewProcessor(s)
	got := processor.Process([]string{"EXPIRE", "missing", "10"})
	if got.Kind() != reply.KindInteger {
		t.Errorf("Kind() = %v, want %v", got.Kind(), reply.KindInteger)
	}
	if got.IntegerValue() != 0 {
		t.Errorf("Value() = %d, want %d", got.IntegerValue(), 0)
	}

	if _, exsits := s.Get("missing"); exsits {
		t.Errorf("key exsists")
	}
}

func TestProcessGetMissingKey(t *testing.T) {
	s := store.NewStore()
	processor := NewProcessor(s)
	got := processor.Process([]string{"GET", "missing"})
	if got.Kind() != reply.NullBulkString {
		t.Errorf("Kind() = %v, want %v", got.Kind(), reply.NullBulkString)
	}
}

func TestProcessDelWithoutKeys(t *testing.T) {
	s := store.NewStore()
	processor := NewProcessor(s)
	got := processor.Process([]string{"DEL"})
	if got.Kind() != reply.Error {
		t.Errorf("Kind() = %v, want %v", got.Kind(), reply.Error)
	}
	if got.Value() != "wrong number of arguments" {
		t.Errorf("Value() = %q, want %q", got.Value(), "wrong number of arguments")
	}
}

func TestProcessDelWithEmptyKey(t *testing.T) {
	s := store.NewStore()
	s.Set("", "empty")
	processor := NewProcessor(s)
	got := processor.Process([]string{"DEL", ""})

	if got.Kind() != reply.KindInteger {
		t.Errorf("Kind() = %v, want %v", got.Kind(), reply.KindInteger)
	}
	if got.IntegerValue() != 1 {
		t.Errorf("Value() = %d, want %d", got.IntegerValue(), 1)
	}

	if _, exsits := s.Get("missing"); exsits {
		t.Errorf("cannnt delete key")
	}
}

func TestProcessPingCaseInsensitive(t *testing.T) {
	processor := Processor{}

	got := processor.Process([]string{"ping"})
	if got.Kind() != reply.SimpleString || got.Value() != "PONG" {
		t.Fatalf("Kind() = %v, want %v, Value() = %v, want = %v", got.Kind(), reply.SimpleString, got.Value(), "PONG")
	}

	got = processor.Process([]string{"PiNg"})
	if got.Kind() != reply.SimpleString || got.Value() != "PONG" {
		t.Fatalf("Kind() = %v, want %v, Value() = %v, want = %v", got.Kind(), reply.SimpleString, got.Value(), "PONG")
	}
}

func TestProcessSetPreservesKeyAndValueCase(t *testing.T) {
	s := store.NewStore()
	processor := NewProcessor(s)

	s.Set("Name", "Alice")
	got := processor.Process([]string{"GET", "Name"})
	if got.Kind() != reply.BulkString {
		t.Errorf("Kind() = %q, want %q", got.Kind(), reply.BulkString)
	}
	if got.Value() != "Alice" {
		t.Errorf("Value() = %q, want %q", got.Value(), "Alice")
	}

	got = processor.Process([]string{"GET", "name"})
	if got.Kind() != reply.NullBulkString {
		t.Errorf("Kind() = %q, want %q", got.Kind(), reply.NullBulkString)
	}
}
