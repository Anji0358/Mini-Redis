package resp

import (
	"bufio"
	"slices"
	"strings"
	"testing"
)

func TestReadCommand(t *testing.T) {
	request := "*1\r\n$4\r\nPING\r\n"
	reader := bufio.NewReader(strings.NewReader((request)))
	got, err := ReadCommand(reader)
	want := []string{"PING"}

	if err != nil || !slices.Equal(got, want) {
		t.Errorf("get: %q,want: %q", got, want)
	}

}
