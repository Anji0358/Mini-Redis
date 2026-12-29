package engine

import (
	"testing"

	"example.com/mini-redis/internal/reply"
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
				t.Fatalf("Kind() = %v, want %v, Value() = %v, want = %v", got.Kind(), reply.BulkString, got.Value(), "Hello")
			}
		})
	}
}
