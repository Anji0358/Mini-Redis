package resp

import (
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
		return WriteBulkString(buf, result.Value())

	case reply.NullBulkString:
		return WriteNullBulkString(buf)

	case reply.KindInteger:
		return WriteInteger(buf, result.IntegerValue())

	case reply.Error:
		return WriteError(buf, result.Value())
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

func WriteNullBulkString(writer io.Writer) error {
	response := "$-1" + crlf
	_, err := io.WriteString(writer, response)
	return err
}

func WriteInteger(writer io.Writer, input int64) error {
	response := ":" + strconv.FormatInt(input, 10) + crlf
	_, err := io.WriteString(writer, response)
	return err
}

func WriteError(writer io.Writer, errMessage string) error {
	if strings.ContainsAny(errMessage, "\r\n") {
		return errors.New("invalid request")
	}

	response := "-ERR " + errMessage + crlf
	_, err := io.WriteString(writer, response)
	return err
}
