package resp

import (
	"bytes"
	"errors"
	"testing"
)

func TestWriteSimpleString(t *testing.T) {
	request := "PONG"
	var buf bytes.Buffer
	err := WriteSimpleString(&buf, request)
	got := buf.String()
	want := "+PONG\r\n"
	if got != want || err != nil {
		t.Errorf("want:%q, got:%q, err:%v", want, got, err)
	}
}

func TestWriteBulkString(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "Normal", input: "hello", want: "$5\r\nhello\r\n"},
		{name: "Empty", input: "", want: "$0\r\n\r\n"},
		{name: "Multibyte", input: "あ", want: "$3\r\nあ\r\n"},
		{name: "CRLF", input: "a\r\nb", want: "$4\r\na\r\nb\r\n"},
		{name: "NUL", input: "a\x00b", want: "$3\r\na\x00b\r\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			err := WriteBulkString(&buf, tt.input)
			got := buf.String()
			if err != nil || got != tt.want {
				t.Fatalf("err :%v, got :%q, want: %q", err, got, tt.want)
			}
		})
	}
}

func TestWriteBulkStringReturnsWriteError(t *testing.T) {
	wantErr := errors.New("write failed")
	writer := failingWriter{err: wantErr}

	err := WriteBulkString(writer, "PONG")

	if !errors.Is(err, wantErr) {
		t.Errorf("got error %v, want %v", err, wantErr)
	}
}

func TestWriteNullBulkString(t *testing.T) {
	var buf bytes.Buffer
	err := WriteNullBulkString(&buf)
	want := "$-1\r\n"
	got := buf.String()
	if got != want || err != nil {
		t.Errorf("want:%q, got:%q, err:%v", want, got, err)
	}
}

func TestWriteInteger(t *testing.T) {
	var buf bytes.Buffer
	request := 1
	err := WriteInteger(&buf, request)
	want := ":1\r\n"
	got := buf.String()
	if got != want || err != nil {
		t.Errorf("want:%q, got:%q, err:%v", want, got, err)
	}
}

func TestWriteError(t *testing.T) {
	var buf bytes.Buffer
	request := "unknown command"
	err := WriteError(&buf, request)
	want := "-ERR unknown command\r\n"
	got := buf.String()
	if got != want || err != nil {
		t.Errorf("want:%q, got:%q, err:%v", want, got, err)
	}
}

func TestWriteSimpleStringRejectsNewLine(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{name: "CR", input: "hello\rworld"},
		{name: "LF", input: "hello\nworld"},
		{name: "CRLF", input: "hello\r\nworld"},
		{name: "LeadingCR", input: "\rhello"},
		{name: "TrailingCR", input: "hello\r"},
		{name: "LeadingLF", input: "\nhello"},
		{name: "TrailingLF", input: "hello\n"},
		{name: "OnlyCR", input: "\r"},
		{name: "OnlyLF", input: "\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			err := WriteSimpleString(&buf, tt.input)
			if err == nil {
				t.Fatal("expected an error, got nil")
			}

			if buf.Len() != 0 {
				t.Errorf("expected empty buffer, got %q", buf.String())
			}
		})
	}
}

func TestWriteSimpleStringAcceptsEmptyString(t *testing.T) {
	var buf bytes.Buffer
	input := ""
	err := WriteSimpleString(&buf, input)
	want := "+\r\n"
	got := buf.String()
	if err != nil || got != want {
		t.Errorf("err:%v,got %q", err, buf.String())
	}
}

func TestWriteSimpleStringAcceptsSingleCharacter(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "Only_r", input: "r", want: "+r\r\n"},
		{name: "Only_n", input: "n", want: "+n\r\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			err := WriteSimpleString(&buf, tt.input)
			got := buf.String()
			if got != tt.want || err != nil {
				t.Errorf("want:%q, got:%q, err:%v", tt.want, got, err)
			}
		})
	}
}

func (w failingWriter) Write(p []byte) (int, error) {
	return 0, w.err
}

type failingWriter struct {
	err error
}

func TestWriteSimpleStringReturnsWriteError(t *testing.T) {
	wantErr := errors.New("write failed")
	writer := failingWriter{err: wantErr}

	err := WriteSimpleString(writer, "PONG")

	if !errors.Is(err, wantErr) {
		t.Errorf("got error %v, want %v", err, wantErr)
	}
}
