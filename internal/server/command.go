package server

import (
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"example.com/mini-redis/internal/resp"
	"example.com/mini-redis/internal/store"
)

const maxKeyBytes = 1 << 10

func handleCommand(w io.Writer, db *store.Store, args []string) error {
	if len(args) == 0 {
		return resp.WriteError(w, "empty command")
	}
	command := strings.ToUpper(args[0])

	switch command {
	case "PING":
		switch len(args) {
		case 1:
			return resp.WriteSimpleString(w, "PONG")
		case 2:
			return resp.WriteBulkString(w, args[1])
		default:
			return resp.WriteError(w, "wrong number of arguments")
		}
	case "GET":
		if len(args) == 2 {
			key := args[1]
			value, ok := db.Get(key)
			if !ok {
				return resp.WriteNullBulkString(w)
			}
			return resp.WriteBulkString(w, value)
		}
		return resp.WriteError(w, "wrong number of arguments")
	case "SET":
		if len(args) == 3 {
			key := args[1]
			value := args[2]
			db.Set(key, value)
			return resp.WriteSimpleString(w, "OK")
		}
		return resp.WriteError(w, "wrong number of arguments")
	case "DEL":
		if len(args) == 1 {
			return resp.WriteError(w, "wrong number of arguments")
		}
		for _, arg := range args[1:] {
			if len(arg) > maxKeyBytes {
				return resp.WriteError(w, "key or value too large")
			}
		}
		count := db.Del(args[1:]...)
		return resp.WriteInteger(w, int64(count))
	case "TTL":
		switch len(args) {
		case 2:
			key := args[1]

			if len(key) > maxKeyBytes {
				return resp.WriteError(w, "key or value too large")
			}

			return resp.WriteInteger(w, db.TTL(key))
		default:
			return resp.WriteError(w, "wrong number of arguments")
		}
	case "EXPIRE":
		switch len(args) {
		case 3:
			key := args[1]
			deadline := args[2]

			if len(key) > maxKeyBytes {
				return resp.WriteError(w, "key or value too large")
			}

			seconds, err := strconv.ParseInt(deadline, 10, 64)
			if err != nil {
				return resp.WriteError(w, "invalid expire time")
			}

			var duration time.Duration

			if seconds > 0 {
				if seconds > math.MaxInt64/int64(time.Second) {
					return resp.WriteError(w, "invalid expire time")
				}

				duration = time.Duration(seconds) * time.Second
			}

			ok := db.Expire(key, duration)

			if ok {
				return resp.WriteInteger(w, 1)
			} else {
				return resp.WriteInteger(w, 0)
			}

		default:
			return resp.WriteError(w, "wrong number of arguments")
		}

	default:
		return resp.WriteError(w, "unknown command")
	}
}
