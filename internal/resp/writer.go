package resp

import (
	"bytes"
	"errors"
	"io"
	"strconv"
	"strings"
)

const (
	crlf = "\r\n"
)

func WriteSimpleString(writer io.Writer, request string) error {
	if strings.ContainsAny(request, "\r\n") {
		return errors.New("invalid request")
	}

	response := "+" + request + crlf
	_, err := io.WriteString(writer, response)
	return err
}

func WriteBulkString(buf *bytes.Buffer, request string) error {
	bulkLen := len(request)
	args := "$" + strconv.Itoa(bulkLen) + crlf + request + crlf
	buf.WriteString(args)
	return nil
}

func WriteNullBulkString(buf *bytes.Buffer) error {
	args := "$-1" + crlf
	buf.WriteString(args)
	return nil
}

func WriteInteger(buf *bytes.Buffer, request int) error {
	args := ":" + strconv.Itoa(request) + crlf
	buf.WriteString(args)
	return nil
}

func WriteError(buf *bytes.Buffer, errMessage string) error {
	args := "-ERR " + errMessage + crlf
	buf.WriteString(args)
	return nil
}
