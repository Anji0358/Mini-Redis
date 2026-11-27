package resp

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

const (
	maxArrayElements   = 1024
	maxBulkStringBytes = 1 << 20
	maxRequestBytes    = 4 << 20
	crlf               = "\r\n"
)

func ReadCommand(r *bufio.Reader) ([]string, error) {
	consumed := 0
	line, err := r.ReadString('\n')
	if line != "" && errors.Is(err, io.EOF) {
		return nil, io.ErrUnexpectedEOF
	}
	if err != nil {
		return nil, err
	}

	if consumed += len(line); consumed > maxRequestBytes {
		return nil, fmt.Errorf("request exceeds %d bytes", maxRequestBytes)
	}

	line, ok := strings.CutSuffix(line, crlf)
	if !ok {
		return nil, fmt.Errorf("invalid array header terminator")
	}

	line, ok = strings.CutPrefix(line, "*")
	if !ok {
		return nil, fmt.Errorf("invalid array header terminator")
	}

	count, err := strconv.Atoi(line)
	if err != nil {
		return nil, err
	}
	if count < 1 || count > maxArrayElements {
		return nil, fmt.Errorf("array element count out of range: %d", count)
	}

	result := make([]string, 0, count)

	for i := 0; i < count; i++ {

		header, err := r.ReadString('\n')
		if errors.Is(err, io.EOF) {
			return nil, io.ErrUnexpectedEOF
		}
		if err != nil {
			return nil, err
		}

		if consumed += len(header); consumed > maxRequestBytes {
			return nil, fmt.Errorf("request exceeds %d bytes", maxRequestBytes)
		}

		header, ok = strings.CutSuffix(header, crlf)
		if !ok {
			return nil, fmt.Errorf("invalid array header terminator")
		}

		header, ok = strings.CutPrefix(header, "$")
		if !ok {
			return nil, fmt.Errorf("invalid array header terminator")
		}

		length, err := strconv.Atoi(header)
		if err != nil {
			return nil, err
		}
		if length < 0 || length > maxBulkStringBytes {
			return nil, fmt.Errorf("bulk string length out of range: %d bytes", length)
		}

		if consumed+length+len(crlf) > maxRequestBytes {
			return nil, fmt.Errorf("request exceeds %d bytes", maxRequestBytes)
		}
		buf := make([]byte, length)

		_, err = io.ReadFull(r, buf)
		if errors.Is(err, io.EOF) {
			return nil, io.ErrUnexpectedEOF
		}
		if err != nil {
			return nil, err
		}

		end := make([]byte, len(crlf))

		_, err = io.ReadFull(r, end)
		if errors.Is(err, io.EOF) {
			return nil, io.ErrUnexpectedEOF
		}
		if err != nil {
			return nil, err
		}

		if string(end) != crlf {
			return nil, fmt.Errorf("invalid bulk string terminator: %q", end)
		}

		consumed += len(buf) + len(end)
		result = append(result, string(buf))
	}

	return result, nil
}
