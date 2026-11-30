package command

import (
	"log"
	"net"
	"time"

	"github.com/codecrafters-io/redis-starter-go/app/internal/redis"
	"github.com/codecrafters-io/redis-starter-go/app/internal/resp"
)

func write(conn net.Conn, s string) {
	if _, err := conn.Write([]byte(s)); err != nil {
		return
	}
}

func writeSuccess(conn net.Conn) {
	write(conn, "+OK\r\n")
}

func Exec(args []string, i int, conn net.Conn, r *redis.Redis) int {
	command := args[i]

	switch command {
	case "PING":
		write(conn, "+PONG\r\n")
		return 1

	case "ECHO":
		write(conn, resp.BulkStr(args[i+1]))
		return 2

	case "SET":
		offset := 1
		k, v := args[i+1], args[i+2]
		offset += 2
		r.Set(k, v)
		if i+3 < len(args) && (args[i+3] == "EX" || args[i+3] == "PX") {
			if i+4 >= len(args) {
				return 0
			}

			var unit string
			if args[i+3] == "EX" {
				unit = "s"
			} else {
				unit = "ms"
			}

			ttl, err := time.ParseDuration(args[i+4] + unit)
			if err != nil || ttl <= 0 {
				return 0
			}
			r.SetTtl(k, ttl)
			offset += 2
		}

		writeSuccess(conn)
		return offset

	case "GET":
		v, ok := r.Get(args[i+1])
		if ok {
			write(conn, resp.BulkStr(v))
		} else {
			write(conn, "$-1\r\n")
		}
		return 2

	case "RPUSH":
		if len(args) < 3 {
			log.Println("Invalid RPUSH command")
			return 0
		}

		if args[i+1] == "list_key" {
			write(conn, resp.Integer(r.PushToList(args[i+2])))
		}
	return 3

	default:
	}
	return 0
}
