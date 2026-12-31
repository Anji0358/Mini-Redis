package resp

import (
	"bytes"
	"errors"
	"io"
	"strconv"
	"strings"

	"example.com/mini-redis/internal/reply"
)

const (
	crlf = "\r\n"
)

func WriteReply(buf io.Writer, result *reply.Result) error {
	switch result.Kind() {
	case reply.SimpleString:
		return WriteSimpleString(buf, result.Value())

	case reply.BulkString:
		bulkLen := len(result.Value())
		response := "$" + strconv.Itoa(bulkLen) + crlf + result.Value() + crlf
		_, err := io.WriteString(buf, response)
		return err
	}

	return nil
}

func WriteSimpleString(writer io.Writer, request string) error {
	if strings.ContainsAny(request, "\r\n") {
		return errors.New("invalid request")
	}

	response := "+" + request + crlf
	_, err := io.WriteString(writer, response)
	return err
}

func WriteBulkString(writer io.Writer, request string) error {
	bulkLen := len(request)
	response := "$" + strconv.Itoa(bulkLen) + crlf + request + crlf
	_, err := io.WriteString(writer, response)
	return err
}

func WriteNullBulkString(buf *bytes.Buffer) error {
	args := "$-1" + crlf
	buf.WriteString(args)
	return nil
}

func WriteInteger(writer io.Writer, input int64) error {
	response := ":" + strconv.FormatInt(input, 10) + crlf
	_, err := io.WriteString(writer, response)
	return err
}

func WriteError(buf *bytes.Buffer, errMessage string) error {
	args := "-ERR " + errMessage + crlf
	buf.WriteString(args)
	return nil
}
