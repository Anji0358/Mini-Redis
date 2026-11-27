package resp

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
)

func TestReadCommandPing(t *testing.T) {
	r := bufio.NewReader(strings.NewReader("*1\r\n$4\r\nPING\r\n"))
	got, err := ReadCommand(r)
	if err != nil {
		t.Fatalf("ReadCommand: %v", err)
	}

	want := []string{"PING"}
	if !slices.Equal(got, want) {
		t.Errorf("ReadCommand = %q, want %q", got, want)
	}
}

func TestRead(t *testing.T) {
	r1 := bufio.NewReader(strings.NewReader("1\r\n$4\r\nPING\r\n"))
	r2 := bufio.NewReader(strings.NewReader("*1\r\n4\r\nPING\r\n"))
	r3 := bufio.NewReader(strings.NewReader("*1\n$4\r\nPING\r\n"))

	readers := [3]*bufio.Reader{r1, r2, r3}

	for i, reader := range readers {
		_, err := ReadCommand(reader)
		if err == nil {
			t.Errorf("case %d: ReadCommand returned nil error, want an error", i+1)
		}
	}
}

func TestReadCommandRejectsEmptyArray(t *testing.T) {
	r := bufio.NewReader(strings.NewReader("*0\r\n"))
	_, err := ReadCommand(r)
	if err == nil {
		t.Fatalf("ReadCommand: %v", err)
	}
}

func TestReadCommandAcceptsEmptyBulkString(t *testing.T) {
	r := bufio.NewReader(strings.NewReader("*2\r\n$4\r\nPING\r\n$0\r\n\r\n"))
	get, err := ReadCommand(r)
	if err != nil {
		t.Fatalf("ReadCommand: %v", err)
	}

	want := []string{"PING", ""}
	if !slices.Equal(get, want) {
		t.Errorf("ReadCommand = %q, want %q", get, want)
	}
}

func TestReadCommandAcceptsMaxBulkStringLength(t *testing.T) {
	const oneMiB = 1 << 20
	payload := strings.Repeat("a", oneMiB)
	request := fmt.Sprintf("*3\r\n$3\r\nSET\r\n$3\r\nkey\r\n$%d\r\n%s\r\n", len(payload), payload)
	r := bufio.NewReader(strings.NewReader(request))

	got, err := ReadCommand(r)
	if err != nil {
		t.Fatalf("ReadCommand with a 1 MiB bulk string: %v", err)
	}

	if want := []string{"SET", "key", payload}; !slices.Equal(got, want) {
		t.Fatal("ReadCommand must return SET, key, and the full 1 MiB payload")
	}
}

func TestReadCommandReturnsEOFOnEmptyInput(t *testing.T) {
	r := bufio.NewReader(strings.NewReader(""))
	_, err := ReadCommand(r)
	if !errors.Is(err, io.EOF) {
		t.Fatalf("ReadCommand error = %v, want %v", err, io.EOF)
	}
}

func TestReadCommandReturnsUnexpectedEOFOnTruncatedRequest(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"partial array header", "*1"},
		{"missing bulk string header", "*1\r\n"},
		{"missing bulk string body", "*1\r\n$4\r\n"},
		{"partial bulk string body", "*1\r\n$4\r\nPI"},
		{"missing bulk string terminator", "*1\r\n$4\r\nPING"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := bufio.NewReader(strings.NewReader(tt.input))
			_, err := ReadCommand(r)
			if !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatalf("ReadCommand error = %v, want %v", err, io.ErrUnexpectedEOF)
			}
		})
	}
}

func TestReadCommandReadsConsecutiveRequests(t *testing.T) {
	ping := "*1\r\n$4\r\nPING\r\n"
	get := "*2\r\n$3\r\nGET\r\n$3\r\nkey\r\n"
	r := bufio.NewReader(strings.NewReader(ping + get))

	got, err := ReadCommand(r)
	want := []string{"PING"}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("ReadCommand = %q, want %q", get, want)
	}

	got, err = ReadCommand(r)
	want = []string{"GET", "key"}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("ReadCommand = %q, want %q", get, want)
	}

	_, err = ReadCommand(r)
	if !errors.Is(err, io.EOF) {
		t.Errorf("ReadCommand = %q, want %q", get, want)
	}
}

func TestReadCommandRejectsRequestOverMaxSize(t *testing.T) {
	value := strings.Repeat("a", 1<<20)

	var builder strings.Builder
	builder.WriteString("*5\r\n")
	builder.WriteString("$3\r\nSET\r\n")

	for i := 0; i < 4; i++ {
		builder.WriteString(fmt.Sprintf("$%d\r\n", len(value)))
		builder.WriteString(value)
		builder.WriteString("\r\n")
	}

	r := bufio.NewReader(strings.NewReader(builder.String()))

	_, err := ReadCommand(r)
	if err == nil {
		t.Fatal("expected request size limit error")
	}
}

func TestReadCommandAcceptsRequestAtMaxSize(t *testing.T) {
	const (
		oneMiB  = 1 << 20
		fourMiB = 4 << 20
	)
	value := strings.Repeat("a", oneMiB)
	bulkHeader := fmt.Sprintf("$%d\r\n", len(value))
	prefix := "*5\r\n$3\r\nSET\r\n" + strings.Repeat(bulkHeader+value+"\r\n", 3)
	// The final bulk length still has the same number of digits as oneMiB.
	lastValue := strings.Repeat("b", fourMiB-len(prefix)-len(bulkHeader)-len("\r\n"))
	request := prefix + fmt.Sprintf("$%d\r\n%s\r\n", len(lastValue), lastValue)
	if len(request) != fourMiB {
		t.Fatalf("test request length = %d, want %d", len(request), fourMiB)
	}

	r := bufio.NewReader(strings.NewReader(request))
	got, err := ReadCommand(r)
	if err != nil {
		t.Fatalf("ReadCommand with a 4 MiB request: %v", err)
	}
	want := []string{"SET", value, value, value, lastValue}
	if !slices.Equal(got, want) {
		t.Fatal("ReadCommand must return SET and all four bulk strings intact")
	}
}
