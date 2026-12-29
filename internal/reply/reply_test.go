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
