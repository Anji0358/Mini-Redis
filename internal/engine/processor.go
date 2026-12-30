package engine

import (
	"strconv"

	"example.com/mini-redis/internal/reply"
	"example.com/mini-redis/internal/store"
)

type Processor struct {
	store store.Store
}

const maxKeyBytes = 1024

func NewProcessor(store *store.Store) *Processor {
	return &Processor{
		store: *store,
	}
}

func (p *Processor) Process(args []string) *reply.Result {
	if len(args) == 0 {

	}

	switch args[0] {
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

		val, ok := p.store.Get(args[1])
		if !ok {
			return reply.NewError("")
		}
		return reply.NewBulkString(val)

	case "DEL":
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
		duration, ok := strconv.Atoi(args[2])

		if ok != nil {
			return reply.NewError("wrong number of duration")
		}

		if p.store.Expire(key, int64(duration)) {
			return reply.NewKindInteger(1)
		}

	case "TTL":
		if len(args) != 2 {
			return reply.NewError("wrong number of arguments")
		}

		return reply.NewKindInteger(p.store.TTL(args[1]))
	}

	return reply.NewError("unknown command")
}
