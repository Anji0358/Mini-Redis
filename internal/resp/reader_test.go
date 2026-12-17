package resp

import (
	"bufio"
	"errors"
	"io"
	"slices"
	"strconv"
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

func TestReadCommandRejectsInvalidArrayPrefix(t *testing.T) {
	request := "+1\r\n$4\r\nPING\r\n"
	reader := bufio.NewReader(strings.NewReader((request)))
	_, err := ReadCommand(reader)
	if err == nil {
		t.Fatalf("ReadCommand() error = nil, want an error for invalid array prefix")
	}
}

func TestReadCommandRejectsNonNumericArrayLength(t *testing.T) {
	request := "*x\r\n"
	reader := bufio.NewReader(strings.NewReader((request)))
	_, err := ReadCommand(reader)
	if err == nil {
		t.Fatalf("ReadCommand() error = nil, want an error for invalid array length")
	}
}

func TestReadCommandRejectsOutOfRangeArrayLength(t *testing.T) {
	request := "*0\r\n"
	reader := bufio.NewReader(strings.NewReader((request)))
	_, err := ReadCommand(reader)
	if err == nil {
		t.Fatalf("ReadCommand() error = nil, want an error for invalid array length")
	}

	request = "*-1\r\n"
	reader = bufio.NewReader(strings.NewReader((request)))
	_, err = ReadCommand(reader)
	if err == nil {
		t.Fatalf("ReadCommand() error = nil, want an error for invalid array length")
	}
}

func TestReadCommandRejectsInvalidArrayHeaderTerminator(t *testing.T) {
	request := "*10\n$4\r\nPING\r\n"
	reader := bufio.NewReader(strings.NewReader((request)))
	_, err := ReadCommand(reader)
	if err == nil {
		t.Fatalf("ReadCommand() error = nil, want an error for invalid array header terminator")
	}
}

func TestReadCommandRejectsInvalidBulkPrefix(t *testing.T) {
	request := "*1\r\n+4\r\nPING\r\n"
	reader := bufio.NewReader(strings.NewReader((request)))
	_, err := ReadCommand(reader)
	if err == nil {
		t.Fatalf("ReadCommand() error = nil, want an error for invalid bulk prefix")
	}
}

func TestReadCommandRejectsInvalidBulkTerminator(t *testing.T) {
	request := "*1\r\n$4\r\nPINGxx"
	reader := bufio.NewReader(strings.NewReader((request)))
	_, err := ReadCommand(reader)
	if err == nil {
		t.Fatalf("ReadCommand() error = nil, want an error for invalid bulk string terminator")
	}
}

func TestReadCommandRejectsTruncatedBulkPayload(t *testing.T) {
	request := "*1\r\n$4\r\nPIN"
	reader := bufio.NewReader(strings.NewReader((request)))
	_, err := ReadCommand(reader)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("ReadCommand() error = %v, want %v", err, io.ErrUnexpectedEOF)
	}
}

func TestReadCommandRejectsNullBulkString(t *testing.T) {
	request := "*1\r\n$-1\r\n"
	reader := bufio.NewReader(strings.NewReader((request)))
	_, err := ReadCommand(reader)
	if err == nil {
		t.Fatalf("ReadCommand() error = nil, want an error for invalid bulklen")
	}
}

func TestReadCommandAcceptsEmptyBulkString(t *testing.T) {
	request := "*3\r\n$3\r\nSET\r\n$3\r\nkey\r\n$0\r\n\r\n"
	reader := bufio.NewReader(strings.NewReader(request))
	got, err := ReadCommand(reader)
	want := []string{"SET", "key", ""}

	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("ReadCommand() = %q, %v, want %q, nil", got, err, want)
	}
}

func TestReadCommandReadsOneRequestAtATime(t *testing.T) {
	pingRequest := "*1\r\n$4\r\nPING\r\n"
	getRequest := "*2\r\n$3\r\nGET\r\n$3\r\nkey\r\n"
	reader := bufio.NewReader(strings.NewReader(pingRequest + getRequest))
	got, err := ReadCommand(reader)
	want := []string{"PING"}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("err = %v, got = %q, want = %q", err, got, want)
	}

	got, err = ReadCommand(reader)
	want = []string{"GET", "key"}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("err = %v, got = %q, want = %q", err, got, want)
	}
}

func TestReadCommandPreservesBulkStringBytes(t *testing.T) {
	value := "a\r\nb\x00c"
	request := "*3\r\n$3\r\nSET\r\n$3\r\nkey\r\n" + "$" + strconv.Itoa(len(value)) + "\r\n" + value + "\r\n"
	reader := bufio.NewReader(strings.NewReader(request))
	got, err := ReadCommand(reader)
	want := []string{"SET", "key", value}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("err = %v, got = %q, want = %q", err, got, want)
	}
}

func TestReadCommandRejectsInvalidBulkHeaderTerminator(t *testing.T) {
	request := "*1\r\n$40\nPING\r\n"
	reader := bufio.NewReader(strings.NewReader(request))
	got, err := ReadCommand(reader)
	if err == nil || got != nil {
		t.Fatalf("err = %v, got = %q", err, got)
	}
}

func TestReadCommandReturnsEOFBeforeRequest(t *testing.T) {
	request := ""
	reader := bufio.NewReader(strings.NewReader(request))
	got, err := ReadCommand(reader)
	if got != nil || !errors.Is(err, io.EOF) {
		t.Fatalf("err = %v, got = %q", err, got)
	}
}

func TestReadCommandRejectsTruncatedArrayHeader(t *testing.T) {
	request := "*1\r"
	reader := bufio.NewReader(strings.NewReader(request))
	got, err := ReadCommand(reader)
	if got != nil || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("err = %v, got = %q", err, got)
	}
}

func TestReadCommandRejectsIncompleteCommand(t *testing.T) {
	request := "*2\r\n$3\r\nGET\r\n"
	reader := bufio.NewReader(strings.NewReader(request))
	got, err := ReadCommand(reader)
	if got != nil || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("err = %v, got = %q", err, got)
	}
}
