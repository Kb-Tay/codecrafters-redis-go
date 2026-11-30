package command

import (
	"net"
	"time"

	"github.com/codecrafters-io/redis-starter-go/app/internal/redis"
	"github.com/codecrafters-io/redis-starter-go/app/internal/resp"
)

type Command struct {
	prevCommand string	
	prevKey string 
}

func write(conn net.Conn, s string) {
	if _, err := conn.Write([]byte(s + "\r\n")); err != nil {
		return
	}
}

func writeSuccess(conn net.Conn) {
	write(conn, "+OK")
}

func (c Command) Exec(args []string, i int, conn net.Conn, r redis.Redis) int {
	command := args[i]

	switch(command) {
	case "PING":
		write(conn, "+PONG")
		return 2

	case "ECHO":
		write(conn, resp.BulkStr(args[i+1]))
		return 2

	case "SET":
		r.Set(args[i+1], args[i+2])
		return 2

	case "EX":
		if c.prevCommand == "SET" && len(c.prevKey) != 0 {
			ttl, err := time.ParseDuration(args[i+2] + "s")
			if err != nil {
				return 0
			}

			r.SetTtl(c.prevKey, ttl)
			writeSuccess(conn)
			return 3
		}

	case "PX":
		if c.prevCommand == "SET" && len(c.prevKey) != 0 {
			ttl, err := time.ParseDuration(args[i+2] + "ms")
			if err != nil {
				return 0
			}

			r.SetTtl(c.prevKey, ttl)
			writeSuccess(conn)
			return 3
		}

	case "GET":
		v, ok := r.Get(args[i+1])
		if ok {
			write(conn, resp.BulkStr(v))
		} else {
			write(conn, "$-1")
		}
	default:
	}
	return 0
}

func New() Command {
	return Command {
		prevKey: "",
		prevCommand: "",
	}
}

