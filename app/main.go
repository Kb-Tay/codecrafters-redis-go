package main

import (
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"time"

	"github.com/codecrafters-io/redis-starter-go/app/internal/redis"
	"github.com/codecrafters-io/redis-starter-go/app/internal/resp"
)

func handle(conn net.Conn, r redis.Redis) {
	defer conn.Close()

	addr := conn.RemoteAddr()
	log.Printf("Client connected: %s", addr)
	defer log.Printf("Client disconnected: %s", addr)

	var req string
	var b [1024]byte

	for {
		n, readErr := conn.Read(b[:])
		req += string(b[:n])

		for len(req) > 0 {
			args, bytesParsed, err := resp.Parse(req)
			log.Println(args)
			if err != nil {
				return
			}
			if bytesParsed == 0 {
				break
			}

			i := 0 
			for i < len(args) {
				if args[i] == "PING" {
					if _, err := conn.Write([]byte("+PONG\r\n")); err != nil {
						return
					}
				}

				if args[i] == "ECHO" {
					// might need consider case where the ECHO arg is not fully parsed
					if _, err := conn.Write([]byte(resp.BulkStr(args[i+1]))); err != nil {
						return
					}

					i += 1
				}

				if args[i] == "SET" {
					r.Set(args[i+1], args[i+2])

					if (len(args) > 3 && (args[i+3] == "EX" || args[i+3] == "PX")) {
						var u string
						if args[i+3] == "EX" {
							u = "s"
						} else {
							u = "ms"
						}
						ttl, err := time.ParseDuration(args[i+4] + u)
						if err != nil {
							log.Println("Invalid Duration")
							return
						}
						r.SetTtl(args[i+1], ttl)
						i += 2
					}

					i += 2

					if _, err := conn.Write([]byte("+OK\r\n")); err != nil {
						return
					}
				}

				if args[i] == "GET" {
					v, ok := r.Get(args[i+1])
					
					if !ok {
						if _, err := conn.Write([]byte("$-1\r\n")); err != nil {
							return
						}
					} else {
						if _, err := conn.Write([]byte(resp.BulkStr(v))); err != nil {
							return
						}
					}


					i += 1
				}

				i += 1
			}

			req = req[bytesParsed:]
		}
		if readErr != nil {
			return
		}
	}
}

func main() {
	// You can use print statements as follows for debugging, they'll be visible when running tests.
	fmt.Println("Logs from your program will appear here!")

	// Uncomment the code below to pass the first stage
	l, err := net.Listen("tcp", "0.0.0.0:6379")
	if err != nil {
		fmt.Println("Failed to bind to port 6379")
		os.Exit(1)
	}
	
	var r = redis.New()

	for {
		conn, err := l.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				os.Exit(1)	
			}

			fmt.Println("Error accepting connection: ", err.Error())
			os.Exit(1)
		}

		go handle(conn, r)
	}
}
