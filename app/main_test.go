package main

import (
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/codecrafters-io/redis-starter-go/app/internal/redis"
)

func TestHandleRepliesToCommandsOnSameConnection(t *testing.T) {
	client, server := net.Pipe()
	t.Cleanup(func() {
		client.Close()
		server.Close()
	})
	if err := client.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	go handle(server, redis.New())

	tests := []struct {
		args []string
		want string
	}{
		{nil, "-ERR empty command\r\n"},
		{[]string{"ECHO"}, "-ERR wrong number of arguments for 'echo' command\r\n"},
		{[]string{"GET"}, "-ERR wrong number of arguments for 'get' command\r\n"},
		{[]string{"SET", "key"}, "-ERR wrong number of arguments for 'set' command\r\n"},
		{[]string{"SET", "key", "value", "PX"}, "-ERR wrong number of arguments for 'set' command\r\n"},
		{[]string{"SET", "key", "value", "PX", "bad"}, "-ERR invalid expire time in 'set' command\r\n"},
		{[]string{"NOPE"}, "-ERR unknown command \"NOPE\"\r\n"},
		{[]string{"GET", "key"}, "$-1\r\n"},
		{[]string{"SET", "key", "value"}, "+OK\r\n"},
		{[]string{"GET", "key"}, "$5\r\nvalue\r\n"},
		{[]string{"RPUSH", "key", "item"}, "-WRONGTYPE Operation against a key holding the wrong kind of value\r\n"},
		{[]string{"RPUSH", "jobs", "item"}, ":1\r\n"},
		{[]string{"BLPOP", "jobs", "0"}, "*2\r\n$4\r\njobs\r\n$4\r\nitem\r\n"},
		{[]string{"LPOP", "jobs"}, "$-1\r\n"},
		{[]string{"BLPOP", "jobs", "0.001"}, "*-1\r\n"},
		{[]string{"RPUSH", "jobs", "next"}, ":1\r\n"},
		{[]string{"LPOP", "jobs"}, "$4\r\nnext\r\n"},
		{[]string{"PING"}, "+PONG\r\n"},
	}

	for _, tc := range tests {
		var request strings.Builder
		fmt.Fprintf(&request, "*%d\r\n", len(tc.args))
		for _, arg := range tc.args {
			fmt.Fprintf(&request, "$%d\r\n%s\r\n", len(arg), arg)
		}
		if _, err := io.WriteString(client, request.String()); err != nil {
			t.Fatalf("sending %q: %v", tc.args, err)
		}

		reply := make([]byte, len(tc.want))
		if _, err := io.ReadFull(client, reply); err != nil {
			t.Fatalf("reading reply for %q: %v", tc.args, err)
		}
		if string(reply) != tc.want {
			t.Fatalf("reply for %q = %q, want %q", tc.args, reply, tc.want)
		}
	}
}
