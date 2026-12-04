package server

import (
	"bufio"
	"net"

	"example.com/mini-redis/internal/resp"
	"example.com/mini-redis/internal/store"
)

func handleConnection(conn net.Conn, db *store.Store) error {
	reader := bufio.NewReader(conn)
	args, err := resp.ReadCommand(reader)
	if err != nil {
		return err
	}
	return handleCommand(conn, db, args)
}
