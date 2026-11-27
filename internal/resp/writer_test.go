package resp

import (
	"bytes"
	"testing"
)

func TestWriteSimpleStringPong(t *testing.T) {
	var buf bytes.Buffer
	err := WriteSimpleString(&buf, "PONG")
	get := buf.String()

	if err != nil || get != "+PONG\r\n" {
		t.Errorf("err %q,get %q", err, get)
	}
}

func TestWriteBulkString(t *testing.T) {
	var buf1 bytes.Buffer
	var buf2 bytes.Buffer
	var buf3 bytes.Buffer

	err := WriteBulkString(&buf1, "alice")
	get := buf1.String()
	if err != nil || get != "$5\r\nalice\r\n" {
		t.Errorf("err %q,get %q", err, get)
	}

	err = WriteBulkString(&buf2, "")
	get = buf2.String()
	if err != nil || get != "$0\r\n\r\n" {
		t.Errorf("err %q,get %q", err, get)
	}

	err = WriteBulkString(&buf3, "猫")
	get = buf3.String()
	if err != nil || get != "$3\r\n猫\r\n" {
		t.Errorf("err %q,get %q", err, get)
	}
}

func TestWriteNullBulkString(t *testing.T) {
	var buf bytes.Buffer
	err := WriteNullBulkString(&buf)
	get := buf.String()
	if err != nil || get != "$-1\r\n" {
		t.Errorf("err %q,get %q", err, get)
	}
}

func TestWriteInteger(t *testing.T) {
	var buf1 bytes.Buffer
	var buf2 bytes.Buffer
	var buf3 bytes.Buffer

	err := WriteInteger(&buf1, 1)
	get := buf1.String()
	if err != nil || get != ":1\r\n" {
		t.Errorf("err %q, get %q", err, get)
	}

	err = WriteInteger(&buf2, 0)
	get = buf2.String()
	if err != nil || get != ":0\r\n" {
		t.Errorf("err %q, get %q", err, get)
	}

	err = WriteInteger(&buf3, -2)
	get = buf3.String()
	if err != nil || get != ":-2\r\n" {
		t.Errorf("err %q, get %q", err, get)
	}
}

func TestWriteError(t *testing.T) {
	var buf bytes.Buffer
	err := WriteError(&buf, "unknown command")
	get := buf.String()
	if err != nil || get != "-ERR unknown command\r\n" {
		t.Errorf("err %q, get %q", err, get)
	}
}

func TestWriteErrorRejectNewlines(t *testing.T) {
	var buf bytes.Buffer
	err := WriteError(&buf, "\rand\n")
	get := buf.String()
	if err == nil || get != "" {
		t.Errorf("err %q, get %q", err, get)
	}
}
