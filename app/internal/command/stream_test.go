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

func TestXRange(t *testing.T) {
	r := redis.New()
	for _, args := range [][]string{
		{"events", "1000-12", "a", "hello world", "a", ""},
		{"events", "1001-0", "b", "two"},
		{"events", "1002-0", "excluded", "value"},
	} {
		if _, err := r.CreateStream(args); err != nil {
			t.Fatal(err)
		}
	}
	r.Set("string", "value", 0)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{
			[]string{"XRANGE", "events", "1000", "1001"},
			"*2\r\n" +
				"*2\r\n$7\r\n1000-12\r\n*4\r\n$1\r\na\r\n$11\r\nhello world\r\n$1\r\na\r\n$0\r\n\r\n" +
				"*2\r\n$6\r\n1001-0\r\n*2\r\n$1\r\nb\r\n$3\r\ntwo\r\n",
		},
		{[]string{"XRANGE", "events", "1001", "1001"}, "*1\r\n*2\r\n$6\r\n1001-0\r\n*2\r\n$1\r\nb\r\n$3\r\ntwo\r\n"},
		{[]string{"XRANGE", "events", "2000", "3000"}, "*0\r\n"},
		{[]string{"XRANGE", "missing", "1000", "1001"}, "*0\r\n"},
		{[]string{"XRANGE", "string", "1000", "1001"}, "-WRONGTYPE Operation against a key holding the wrong kind of value\r\n"},
		{[]string{"XRANGE", "events", "bad", "1001"}, "-ERR Invalid stream ID specified as stream command argument\r\n"},
		{[]string{"XRANGE"}, "-ERR wrong number of arguments for 'xrange' command\r\n"},
		{[]string{"XRANGE", "events", "1000", "1001", "extra"}, "-ERR wrong number of arguments for 'xrange' command\r\n"},
	} {
		if got := Exec(r, tc.args); got != tc.want {
			t.Errorf("Exec(%q) = %q, want %q", tc.args, got, tc.want)
		}
	}
}

func TestXRead(t *testing.T) {
	r := redis.New()
	if _, err := r.CreateStream([]string{"some_key", "1526985054079-0", "temperature", "37", "humidity", "94"}); err != nil {
		t.Fatal(err)
	}
	want := "*1\r\n*2\r\n$8\r\nsome_key\r\n*1\r\n*2\r\n$15\r\n1526985054079-0\r\n*4\r\n$11\r\ntemperature\r\n$2\r\n37\r\n$8\r\nhumidity\r\n$2\r\n94\r\n"
	r.Set("string", "value", 0)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"XREAD", "STREAMS", "some_key", "0-0"}, want},
		{[]string{"XREAD", "streams", "some_key", "1526985054078-99"}, want},
		{[]string{"XREAD", "STREAMS", "some_key", "1526985054079-0"}, "*-1\r\n"},
		{[]string{"XREAD", "STREAMS", "some_key", "1526985054080-0"}, "*-1\r\n"},
		{[]string{"XREAD", "STREAMS", "missing", "0-0"}, "*-1\r\n"},
		{[]string{"XREAD", "STREAMS", "string", "0-0"}, "-WRONGTYPE Operation against a key holding the wrong kind of value\r\n"},
		{[]string{"XREAD", "STREAMS", "some_key", "bad"}, "-ERR Invalid stream ID specified as stream command argument\r\n"},
		{[]string{"XREAD", "STREAMS", "some_key", "1-"}, "-ERR Invalid stream ID specified as stream command argument\r\n"},
		{[]string{"XREAD", "STREAMS", "some_key", "1-18446744073709551616"}, "-ERR Invalid stream ID specified as stream command argument\r\n"},
		{[]string{"XREAD", "WRONG", "some_key", "0-0"}, "-ERR syntax error\r\n"},
		{[]string{"XREAD"}, "-ERR wrong number of arguments for 'xread' command\r\n"},
	} {
		if got := Exec(r, tc.args); got != tc.want {
			t.Errorf("Exec(%q) = %q, want %q", tc.args, got, tc.want)
		}
	}
}
