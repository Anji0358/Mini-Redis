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
