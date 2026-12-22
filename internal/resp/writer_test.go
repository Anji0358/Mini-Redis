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
