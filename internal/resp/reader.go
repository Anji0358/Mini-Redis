package resp

import (
	"bufio"
	"errors"
	"io"
	"strconv"
	"strings"
)

func ReadCommand(reader *bufio.Reader) ([]string, error) {
	arrayHeader, err := reader.ReadString('\n')
	if len(arrayHeader) > 0 && errors.Is(err, io.EOF) {
		return nil, io.ErrUnexpectedEOF
	}

	if err != nil {
		return nil, err
	}

	if arrayHeader[0] != '*' {
		return nil, errors.New("invalid RESP array prefix")
	}

	if !strings.HasSuffix(arrayHeader, "\r\n") {
		return nil, errors.New("invali RESP array header terminator")
	}

	arrayLen, err := strconv.Atoi(arrayHeader[1 : len(arrayHeader)-2])

	if err != nil || arrayLen <= 0 {
		return nil, errors.New("invalid RESP array length")
	}

	args := make([]string, 0, arrayLen)
	for i := 0; i < arrayLen; i++ {
		bulkHeader, err := reader.ReadString('\n') //ヘッダー　ex. $4\r\n
		if errors.Is(err, io.EOF) {
			return nil, io.ErrUnexpectedEOF
		}
		if err != nil {
			return nil, err
		}

		if len(bulkHeader) == 0 || bulkHeader[0] != '$' {
			return nil, errors.New("invalid RESP bulk prefix")
		}

		if !strings.HasSuffix(bulkHeader, "\r\n") {
			return nil, errors.New("invalid RESP bulk header terminator")
		}

		bulkLen, err := strconv.Atoi(bulkHeader[1 : len(bulkHeader)-2])
		if err != nil {
			return nil, err
		}
		if bulkLen < 0 {
			return nil, errors.New("invalid RESP bulk length")
		}

		payload := make([]byte, bulkLen) //実際のデータ　ex. PING
		if _, err = io.ReadFull(reader, payload); err != nil {
			return nil, err
		}

		crlf := make([]byte, 2)
		if _, err = io.ReadFull(reader, crlf); err != nil {
			return nil, err
		}
		if crlf[0] != '\r' || crlf[1] != '\n' {
			return nil, errors.New("invalid RESP bulk string terminator")
		}

		args = append(args, string(payload))
	}

	return args, nil
}
