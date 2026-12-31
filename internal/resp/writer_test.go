package resp

import (
	"bytes"
	"errors"
	"math"
	"testing"

	"example.com/mini-redis/internal/reply"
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
	tests := []struct {
		name  string
		input int64
		want  string
	}{
		{name: "Positive", input: 1, want: ":1\r\n"},
		{name: "Zero", input: 0, want: ":0\r\n"},
		{name: "Negative", input: -1, want: ":-1\r\n"},
		{name: "MaxInt64", input: math.MaxInt64, want: ":9223372036854775807\r\n"},
		{name: "MinInt64", input: math.MinInt64, want: ":-9223372036854775808\r\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			err := WriteInteger(&buf, tt.input)

			if got := buf.String(); got != tt.want || err != nil {
				t.Errorf("want:%q, got:%q, err:%v", tt.want, got, err)
			}
		})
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

func TestWriteSequentialResponse(t *testing.T) {
	var buf bytes.Buffer

	if err := WriteSimpleString(&buf, "PONG"); err != nil {
		t.Fatalf("WriteSimpleString failed: %v", err)
	}

	if err := WriteBulkString(&buf, "Alice"); err != nil {
		t.Fatalf("WriteBulkString failed: %v", err)
	}

	if err := WriteNullBulkString(&buf); err != nil {
		t.Fatalf("WriteNullBulkString failed: %v", err)
	}

	if err := WriteInteger(&buf, 1); err != nil {
		t.Fatalf("WriteInteger failed: %v", err)
	}

	if err := WriteError(&buf, "unknown command"); err != nil {
		t.Fatalf("WriteError failed: %v", err)
	}

	want := "+PONG\r\n" +
		"$5\r\nAlice\r\n" +
		"$-1\r\n" +
		":1\r\n" +
		"-ERR unknown command\r\n"

	got := buf.String()

	if got != want {
		t.Errorf("want: %q, got: %q", want, got)
	}
}

func TestWriteReply(t *testing.T) {
	var buf bytes.Buffer
	result := reply.NewSimpleString("PONG")
	err := WriteReply(&buf, result)
	expect := "+PONG\r\n"
	if got := buf.String(); got != expect || err != nil {
		t.Errorf("got: %q, expect: %q", got, expect)
	}
}

func TestWriteReplyEmptyBulkString(t *testing.T) {
	var buf bytes.Buffer
	result := reply.NewBulkString("")
	err := WriteReply(&buf, result)
	expect := "$0\r\n\r\n"
	if got := buf.String(); got != expect || err != nil {
		t.Errorf("got: %q, expect: %q", got, expect)
	}
}

func TestWriteReplyBulkStringPreservesBytes(t *testing.T) {
	var buf bytes.Buffer
	result := reply.NewBulkString("あ\r\n")
	err := WriteReply(&buf, result)
	expect := "$5\r\nあ\r\n\r\n"
	if got := buf.String(); got != expect || err != nil {
		t.Errorf("got: %q, expect: %q", got, expect)
	}
}

func TestWriteReplySimpleStringRejectsNewLine(t *testing.T) {
	var buf bytes.Buffer
	result := reply.NewSimpleString("OK\nNG")
	err := WriteReply(&buf, result)
	if err == nil {
		t.Errorf("need err ,but nothing")
	}
	if got := buf.String(); len(got) != 0 {
		t.Errorf("got: %q, expect: nothing", got)
	}
}

func TestWriteReplyReturnsWriteError(t *testing.T) {
	wantErr := errors.New("write failed")
	writer := failingWriter{err: wantErr}

	tests := []struct {
		name   string
		result *reply.Result
	}{
		{name: "SimpleString", result: reply.NewSimpleString("PONG")},
		{name: "BulkString", result: reply.NewBulkString("Alice")},
		{name: "NullBulkString", result: reply.NewNullBulkString()},
		{name: "Integer", result: reply.NewKindInteger(1)},
		{name: "Error", result: reply.NewError("unknown command")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := WriteReply(writer, tt.result)

			if !errors.Is(err, wantErr) {
				t.Errorf("WriteReply() error = %v, want %v", err, wantErr)
			}
		})
	}
}

func TestWriteReplyNullBulkString(t *testing.T) {
	var buf bytes.Buffer
	result := reply.NewNullBulkString()

	err := WriteReply(&buf, result)

	expect := "$-1\r\n"
	if got := buf.String(); got != expect || err != nil {
		t.Errorf("got: %q, expect: %q", got, expect)
	}
}

func TestWriteReplyInteger(t *testing.T) {
	var buf bytes.Buffer
	result := reply.NewKindInteger(-2)

	err := WriteReply(&buf, result)

	expect := ":-2\r\n"
	if got := buf.String(); got != expect || err != nil {
		t.Errorf("got: %q, expect: %q", got, expect)
	}
}

func TestWriteReplyError(t *testing.T) {
	var buf bytes.Buffer
	result := reply.NewError("unknown command")

	err := WriteReply(&buf, result)

	expect := "-ERR unknown command\r\n"
	if got := buf.String(); got != expect || err != nil {
		t.Errorf("got: %q, expect: %q", got, expect)
	}
}

func TestWriteReplyErrorRejectsNewLine(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{name: "CR", input: "bad\rmessage"},
		{name: "LF", input: "bad\nmessage"},
		{name: "CRLF", input: "bad\r\nmessage"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			result := reply.NewError(tt.input)
			err := WriteReply(&buf, result)
			if err == nil {
				t.Errorf("need err ,but nothing")
			}
			if got := buf.String(); len(got) != 0 {
				t.Errorf("got: %q, expect: nothing", got)
			}
		})
	}
}
