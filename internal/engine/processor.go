package engine

import "example.com/mini-redis/internal/reply"

type Processor struct{}

func (p *Processor) Process(args []string) *reply.Result {
	return reply.NewSimpleString("PONG")
}
