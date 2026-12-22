package resp

import "bytes"

const (
	crlf = "\r\n"
)

func WriteSimpleString(buf *bytes.Buffer, request string) error {
	args := "+" + request + crlf
	buf.WriteString(args)
	return nil
}
