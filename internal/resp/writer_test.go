package resp

import (
	"bytes"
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
	request := "hello"
	var buf bytes.Buffer
	err := WriteBulkString(&buf, request)
	want := "$5\r\nhello\r\n"
	got := buf.String()
	if got != want || err != nil {
		t.Errorf("want:%q, got:%q, err:%v", want, got, err)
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
