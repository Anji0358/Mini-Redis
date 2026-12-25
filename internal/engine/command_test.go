package engine

import (
	"testing"
)

func TestProcessPing(t *testing.T) {
	input := []string{"PING"}
	processer := NewProcesser(store)
	got, err := ProcessCommand(input)
}
