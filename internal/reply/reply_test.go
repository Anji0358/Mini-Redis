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
	result := NewInteger(int64(2))
	if got := result.Kind(); got != integer {
		t.Fatalf("Kind() = %v, want %v", got, integer)
	}

	if got := result.IntegerValue(); got != int64(2) {
		t.Fatalf("Value() = %d, want %d", got, int64(2))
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
