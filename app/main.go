package main

import (
	"errors"
	"fmt"
	"log"
	"net"
	"os"

	"github.com/codecrafters-io/redis-starter-go/app/internal/command"
	"github.com/codecrafters-io/redis-starter-go/app/internal/redis"
	"github.com/codecrafters-io/redis-starter-go/app/internal/resp"
)

func handle(conn net.Conn, r redis.Redis) {
	defer conn.Close()

	addr := conn.RemoteAddr()
	log.Printf("Client connected: %s", addr)
	defer log.Printf("Client disconnected: %s", addr)
	
	args := resp.ParseArg(conn)
	fmt.Println(args)

	if len(args) <= 0 {
		return
	}

	i := 0
	for i < len(args) {
		n := command.Exec(args, i, conn, r)
		if n == 0 {
			log.Println("Failed to parse command")
			break
		}

		i += n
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
