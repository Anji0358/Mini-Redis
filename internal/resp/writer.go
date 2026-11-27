package resp

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

func WriteSimpleString(w io.Writer, value string) error {
	prefix := "+"
	data := prefix + value + crlf
	_, err := io.WriteString(w, data)

	return err
}

func WriteBulkString(w io.Writer, value string) error {
	prefix := "$"
	data := prefix + strconv.Itoa(len(value)) + crlf + value + crlf
	_, err := io.WriteString(w, data)

	return err
}

func WriteNullBulkString(w io.Writer) error {
	prefix := "$-1"
	data := prefix + crlf
	_, err := io.WriteString(w, data)
	return err
}

func WriteInteger(w io.Writer, value int64) error {
	prefix := ":"
	data := prefix + strconv.FormatInt(value, 10) + crlf
	_, err := io.WriteString(w, data)
	return err
}

func WriteError(w io.Writer, message string) error {
	if strings.ContainsAny(message, "\r\n") {
		return fmt.Errorf("本文には改行を含められません")
	}
	prefix := "-ERR "
	data := prefix + message + crlf
	_, err := io.WriteString(w, data)
	return err
}
