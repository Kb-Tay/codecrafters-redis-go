package command

import (
	"errors"
	"fmt"
	"log"
	"net"
	"strconv"
	"time"

	"github.com/codecrafters-io/redis-starter-go/app/internal/redis"
	"github.com/codecrafters-io/redis-starter-go/app/internal/resp"
)

var (
	errInvalidInteger = errors.New("ERR value is not an integer or out of range")
	errLPushArity     = errors.New("ERR wrong number of arguments for 'lpush' command")
)

func write(conn net.Conn, s string) {
	if _, err := conn.Write([]byte(s)); err != nil {
		return
	}
}

func writeSuccess(conn net.Conn) {
	write(conn, "+OK\r\n")
}

func invalidCommand(name string) error {
	return fmt.Errorf("Invalid %s command", name)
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
		var ttl time.Duration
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

			var err error
			ttl, err = time.ParseDuration(args[i+4] + unit)
			if err != nil || ttl <= 0 {
				return 0
			}
			offset += 2
		}

		r.Set(k, v, ttl)
		writeSuccess(conn)
		return offset

	case "GET":
		v, ok, err := r.Get(args[i+1])
		switch {
		case err != nil:
			write(conn, resp.Error(err))
		case ok:
			write(conn, resp.BulkStr(v))
		default:
			write(conn, "$-1\r\n")
		}
		return 2

	case "RPUSH":
		if len(args)-i < 3 {
			log.Println(invalidCommand(command))
			return 0
		}

		k, items := args[i+1], args[i+2:]

		for i, item := range items {
			length, err := r.PushToList(k, item)

			if err != nil {
				write(conn, resp.Error(err))
				return 0
			}

			if i == len(items)-1 {
				write(conn, resp.Integer(length))
			}
		}

		return 2 + len(items)

	case "LPUSH":
		count := len(args) - i
		if count < 3 {
			write(conn, resp.Error(errLPushArity))
			return count
		}

		length, err := r.PrependToList(args[i+1], args[i+2:])
		if err != nil {
			write(conn, resp.Error(err))
		} else {
			write(conn, resp.Integer(length))
		}
		return count

	case "LRANGE":
		if len(args)-i < 4 {
			log.Println(invalidCommand(command))
			return 0
		}
		start, startErr := strconv.Atoi(args[i+2])
		end, endErr := strconv.Atoi(args[i+3])
		if startErr != nil || endErr != nil {
			write(conn, resp.Error(errInvalidInteger))
			return 4
		}

		items, err := r.GetElements(args[i+1], start, end)
		if err != nil {
			write(conn, resp.Error(err))
		} else {
			write(conn, resp.List(items))
		}
		return 4


		case "LLEN":
			if len(args)-i < 2 {
				log.Println(invalidCommand(command))
			return 0
		}
			
		write(conn, resp.Integer(r.GetListLength(args[i+1])))

		return 2	

	case "LPOP":
		if len(args)-i < 2 {
			log.Println(invalidCommand(command))
			return 0
		}

		n := 1
		if len(args)-i >= 3 {
			l, err := strconv.Atoi(args[i+2])
			if err != nil {
				log.Println(errInvalidInteger)
				return 0
			}

			n = l
		}
	
		popItems := make([]redis.Entry, 0)
		for range n {
			ele, isRemoved := r.PopLeft(args[i+1])
			if !isRemoved {
				break	
			}

			popItems = append(popItems, ele)	
		}

		if len(popItems) > 1 {
			write(conn, resp.List(popItems))
		} 

		if len(popItems) == 1 {
			write(conn, resp.BulkStr(popItems[0].String))
		}

		if len(popItems) == 0 {
			write(conn, resp.NullStr())
		}

		if n > 1 {
			return 3
		}

		return 2

		default:
	}
	return 0
}
