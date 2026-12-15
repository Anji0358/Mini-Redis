package resp

import (
	"bufio"
	"errors"
	"io"
	"strconv"
)

func ReadCommand(reader *bufio.Reader) ([]string, error) {
	arrayHeader, err := reader.ReadString('\n')

	if err != nil {
		return nil, err
	}

	if len(arrayHeader) == 0 || arrayHeader[0] != '*' {
		return nil, errors.New("invalid RESP array prefix")
	}

	arrayLen, err := strconv.Atoi(arrayHeader[1 : len(arrayHeader)-2])
	args := make([]string, 0, arrayLen)
	for i := 0; i < arrayLen; i++ {
		bulkHeader, err := reader.ReadString('\n')

		if err != nil {
			return nil, err
		}

		bulkLen, err := strconv.Atoi(bulkHeader[1 : len(bulkHeader)-2])

		if err != nil {
			return nil, err
		}

		payload := make([]byte, bulkLen)
		_, err = io.ReadFull(reader, payload)

		crlf := make([]byte, 2)
		_, err = io.ReadFull(reader, crlf)

		args = append(args, string(payload))
	}

	return args, nil
}
