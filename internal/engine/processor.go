package engine

import "example.com/mini-redis/internal/reply"

type Processor struct{}

func (p *Processor) Process(args []string) *reply.Result {
	if len(args) == 0 {

	}

	switch args[0] {
	case "PING":
		if len(args[1:]) == 0 {
			return reply.NewSimpleString("PONG")
		} else if len(args[1:]) == 1 {
			return reply.NewBulkString(args[1])
		}
	}

	return nil
}
