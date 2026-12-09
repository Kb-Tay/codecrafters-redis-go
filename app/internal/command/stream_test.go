package command

import (
	"testing"

	"github.com/codecrafters-io/redis-starter-go/app/internal/redis"
)

func TestXAdd(t *testing.T) {
	r := redis.New()
	r.Set("string", "value", 0)
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"XADD", "events", "0-0", "field", "value"}, "-ERR The ID specified in XADD must be greater than 0-0\r\n"},
		{[]string{"TYPE", "events"}, "+none\r\n"},
		{[]string{"XADD", "events", "1-0", "field", "value"}, "$3\r\n1-0\r\n"},
		{[]string{"TYPE", "events"}, "+stream\r\n"},
		{[]string{"XADD", "events", "1-0", "field", "value"}, "-ERR The ID specified in XADD is equal or smaller than the target stream top item\r\n"},
		{[]string{"XADD", "events", "0-9", "field", "value"}, "-ERR The ID specified in XADD is equal or smaller than the target stream top item\r\n"},
		{[]string{"XADD", "events", "1-1", "field", "value"}, "$3\r\n1-1\r\n"},
		{[]string{"XADD", "events", "2-0", "field", "value"}, "$3\r\n2-0\r\n"},
		{[]string{"XADD", "other", "0-1", "field", "value"}, "$3\r\n0-1\r\n"},
		{[]string{"XADD", "string", "1-0", "field", "value"}, "-WRONGTYPE Operation against a key holding the wrong kind of value\r\n"},
		{[]string{"XADD", "events", "bad", "field", "value"}, "-ERR Invalid stream ID specified as stream command argument\r\n"},
		{[]string{"XADD"}, "-ERR wrong number of arguments for 'xadd' command\r\n"},
		{[]string{"XADD", "events"}, "-ERR wrong number of arguments for 'xadd' command\r\n"},
		{[]string{"XADD", "events", "3-0"}, "-ERR wrong number of arguments for 'xadd' command\r\n"},
		{[]string{"XADD", "events", "3-0", "field"}, "-ERR wrong number of arguments for 'xadd' command\r\n"},
		{[]string{"XADD", "events", "3-0", "field", "value", "unpaired"}, "-ERR wrong number of arguments for 'xadd' command\r\n"},
		{[]string{"XADD", "events", "2-*", "field", "value with spaces"}, "$3\r\n2-1\r\n"},
	}
	for _, tc := range tests {
		if got := Exec(r, tc.args); got != tc.want {
			t.Errorf("Exec(%q) = %q, want %q", tc.args, got, tc.want)
		}
	}
}
