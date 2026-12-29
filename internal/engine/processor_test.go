package engine

import (
	"testing"

	"example.com/mini-redis/internal/reply"
)

func TestProcessPing(t *testing.T) {
	request := []string{"PING"}
	processor := Processor{}
	got := processor.Process(request)

	if got.Kind() != reply.SimpleString || got.Value() != "PONG" {
		t.Fatalf("Kind() = %v, want %v, Value() = %v, want = %v", got.Kind(), reply.SimpleString, got.Value(), "PONG")
	}
}
