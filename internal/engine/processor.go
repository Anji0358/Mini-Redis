package engine

import (
	"math"
	"strconv"
	"time"

	"example.com/mini-redis/internal/reply"
	"example.com/mini-redis/internal/store"
)

type Processor struct {
	store store.Store
}

const (
	maxKeyBytes      = 1024
	maxExpireSeconds = int64(math.MaxInt64 / time.Second)
)

func NewProcessor(store *store.Store) *Processor {
	return &Processor{
		store: *store,
	}
}

func (p *Processor) Process(args []string) *reply.Result {
	if len(args) == 0 {

	}

	command := []byte(args[0])
	for i, b := range command {
		if 'a' <= b && b <= 'z' {
			command[i] = b - ('a' - 'A')
		}
	}

	switch string(command) {
	case "PING":
		if len(args[1:]) == 0 {
			return reply.NewSimpleString("PONG")
		} else if len(args[1:]) == 1 {
			return reply.NewBulkString(args[1])
		} else {
			return reply.NewError("wrong number of arguments")
		}

	case "SET":
		if len(args) != 3 {
			return reply.NewError("wrong number of arguments")
		}

		key := args[1]

		if len(key) > maxKeyBytes {
			return reply.NewError("key or value too large")
		}

		p.store.Set(args[1], args[2])
		return reply.NewSimpleString("OK")

	case "GET":
		if len(args) != 2 {
			return reply.NewError("wrong number of arguments")
		}

		if key := args[1]; len(key) > maxKeyBytes {
			return reply.NewError("key or value too large")
		}

		val, ok := p.store.Get(args[1])
		if !ok {
			return reply.NewNullBulkString()
		}
		return reply.NewBulkString(val)

	case "DEL":
		if len(args) == 1 {
			return reply.NewError("wrong number of arguments")
		}

		keys := args[1:]

		for _, key := range keys {
			if len(key) > maxKeyBytes {
				return reply.NewError("key or value too large")
			}
		}
		counts := p.store.Del(keys...)
		return reply.NewKindInteger(int64(counts))

	case "EXPIRE":
		if len(args) != 3 {
			return reply.NewError("wrong number of arguments")
		}

		key := args[1]
		if len(key) > maxKeyBytes {
			return reply.NewError("key or value too large")
		}

		seconds, err := strconv.ParseInt(args[2], 10, 64)
		if err != nil || int64(seconds) > maxExpireSeconds {
			return reply.NewError("invalid expire time")
		}

		result := p.store.Expire(key, int64(seconds))
		if result {
			return reply.NewKindInteger(1)
		} else if !result {
			return reply.NewKindInteger(0)
		}

	case "TTL":
		if len(args) != 2 {
			return reply.NewError("wrong number of arguments")
		}

		if key := args[1]; len(key) > maxKeyBytes {
			return reply.NewError("key or value too large")
		}

		return reply.NewKindInteger(p.store.TTL(args[1]))
	}

	return reply.NewError("unknown command")
}
