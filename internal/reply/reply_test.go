package reply

import (
	"testing"
)

func TestSimpleStiringReply(t *testing.T) {
	result := NewSimpleString("PONG")

	if got := result.Kind(); got != SimpleString {
		t.Fatalf("Kind() = %v, want %v", got, SimpleString)
	}

	if got := result.Value(); got != "PONG" {
		t.Fatalf("Value() = %q, want %q", got, "PONG")
	}
}

func TestBulkStringReply(t *testing.T) {
	result := NewBulkString("Alice")
	if got := result.Kind(); got != BulkString {
		t.Fatalf("Kind() = %v, want %v", got, BulkString)
	}

	if got := result.Value(); got != "Alice" {
		t.Fatalf("Value() = %q, want %q", got, "Alice")
	}
}

func TestNullBulkStringReply(t *testing.T) {
	result := NewNullBulkString()
	if got := result.Kind(); got != NullBulkString {
		t.Fatalf("Kind() = %v, want %v", got, NullBulkString)
	}
}

func TestIntegerReply(t *testing.T) {
	tests := []struct {
		name  string
		value int64
	}{
		{name: "positive", value: 2},
		{name: "zero", value: 0},
		{name: "negative", value: -2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := NewKindInteger(tt.value)

			if got := result.Kind(); got != KindInteger {
				t.Fatalf("Kind() = %v, want %v", got, KindInteger)
			}

			if got := result.IntegerValue(); got != tt.value {
				t.Fatalf("IntegerValue() = %d, want %d", got, tt.value)
			}
		})
	}
}

func TestErrorReply(t *testing.T) {
	result := NewError("unknown command")
	if got := result.Kind(); got != Error {
		t.Fatalf("Kind() = %v, want %v", got, Error)
	}

	if got := result.Value(); got != "unknown command" {
		t.Fatalf("Value() = %q, want %q", got, "unknown command")
	}
}

func TestEmptyBulkStringReply(t *testing.T) {
	result := NewBulkString("")

	if got := result.Kind(); got != BulkString {
		t.Fatalf("Kind() = %v, want %v", got, BulkString)
	}

	if got := result.Value(); got != "" {
		t.Fatalf("Value() = %q, want %q", got, "")
	}
}
