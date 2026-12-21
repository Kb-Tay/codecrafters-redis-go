package command

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/codecrafters-io/redis-starter-go/app/internal/redis"
	"github.com/codecrafters-io/redis-starter-go/app/internal/resp"
)

var (
	errEmptyCommand   = errors.New("ERR empty command")
	errInvalidInteger = errors.New("ERR value is not an integer or out of range")
	errInvalidTimeout = errors.New("ERR timeout is not a valid non-negative number")
	errInvalidExpiry  = errors.New("ERR invalid expire time in 'set' command")
	errSyntax         = errors.New("ERR syntax error")
)

func wrongArity(name string) string {
	return resp.Error(fmt.Errorf("ERR wrong number of arguments for '%s' command", strings.ToLower(name)))
}

func Exec(r *redis.Redis, args []string) string {
	if len(args) == 0 {
		return resp.Error(errEmptyCommand)
	}
	name := args[0]

	switch name {
	case "PING":
		if len(args) > 2 {
			return wrongArity(name)
		}
		return "+PONG\r\n"

	case "ECHO":
		if len(args) != 2 {
			return wrongArity(name)
		}
		return resp.BulkStr(args[1])

	case "SET":
		return execSet(r, args)

	case "GET":
		if len(args) != 2 {
			return wrongArity(name)
		}
		value, found, err := r.Get(args[1])
		if err != nil {
			return resp.Error(err)
		}
		if !found {
			return resp.NullStr()
		}
		return resp.BulkStr(value)

	case "RPUSH", "LPUSH":
		if len(args) < 3 {
			return wrongArity(name)
		}
		var length int
		var err error
		if name == "RPUSH" {
			length, err = r.PushToList(args[1], args[2:]...)
		} else {
			length, err = r.PrependToList(args[1], args[2:])
		}
		if err != nil {
			return resp.Error(err)
		}
		return resp.Integer(length)

	case "LRANGE":
		if len(args) != 4 {
			return wrongArity(name)
		}
		start, startErr := strconv.Atoi(args[2])
		end, endErr := strconv.Atoi(args[3])
		if startErr != nil || endErr != nil {
			return resp.Error(errInvalidInteger)
		}
		items, err := r.GetElements(args[1], start, end)
		if err != nil {
			return resp.Error(err)
		}
		return resp.List(items)

	case "LLEN":
		if len(args) != 2 {
			return wrongArity(name)
		}
		return resp.Integer(r.GetListLength(args[1]))

	case "BLPOP":
		return execBLPop(r, args)

	case "LPOP":
		return execLPop(r, args)

	case "TYPE":
		return resp.SimpleStr(string(r.GetType(args[1])))

	case "XADD":
		if len(args) < 5 || len(args)%2 == 0 {
			return wrongArity(name)
		}

		id, err := r.CreateStream(args[1:])
		if err != nil {
			return resp.Error(err)
		}
		return resp.BulkStr(id)

	case "XRANGE":
		if len(args) != 4 {
			return wrongArity(name)
		}

		records, err := r.QueryStreamByRange(args[1:])

		if err != nil {
			return resp.Error(err)
		}

		respArr := parseStreamRecords(records)
		return resp.Array(respArr)

	case "XREAD":
		if len(args) < 4 || (len(args)-2)%2 != 0 {
			return wrongArity(name)
		}
		if !strings.EqualFold(args[1], "STREAMS") {
			return resp.Error(errSyntax)
		}

		records, err := r.QueryMultipleStreams(args[2:])
		if err != nil {
			return resp.Error(err)
		}

		streamsArr := make([]string, 0)

		for i, r := range records {
			if len(r) == 0 {
				continue
			}

			streamResp := parseStreamRecords(r)
			recordsArr := resp.Array(streamResp)
			keyStr := resp.BulkStr(args[i+2])

			keyRecords := make([]string, 0)
			keyRecords = append(keyRecords, keyStr, recordsArr)
			streamsArr = append(streamsArr, resp.Array(keyRecords))
		}

		if len(streamsArr) == 0 {
			return "*-1\r\n"
		}

		return resp.Array(streamsArr)

	default:
		return resp.Error(fmt.Errorf("ERR unknown command %q", name))
	}
}

// returns a resp array of the all keys to an id
func parseStreamRecords(records []redis.StreamRecord) []string {
	respArr := make([]string, 0, len(records))
	for _, r := range records {
		id := resp.BulkStr(strconv.FormatUint(r.ID.Millis, 10) + "-" + strconv.FormatUint(r.ID.Seq, 10))

		fv := make([]string, 0, 2*len(r.Fields))
		for _, f := range r.Fields {
			fv = append(fv, resp.BulkStr(f.Field))
			fv = append(fv, resp.BulkStr(f.Value))
		}

		respArr = append(respArr, resp.Array([]string{id, resp.Array(fv)}))
	}

	return respArr
}

func execSet(r *redis.Redis, args []string) string {
	if len(args) != 3 && len(args) != 5 {
		return wrongArity(args[0])
	}

	var ttl time.Duration
	if len(args) == 5 {
		var unit string
		switch args[3] {
		case "EX":
			unit = "s"
		case "PX":
			unit = "ms"
		default:
			return resp.Error(errSyntax)
		}

		var err error
		ttl, err = time.ParseDuration(args[4] + unit)
		if err != nil || ttl <= 0 {
			return resp.Error(errInvalidExpiry)
		}
	}

	r.Set(args[1], args[2], ttl)
	return "+OK\r\n"
}

func execBLPop(r *redis.Redis, args []string) string {
	if len(args) != 3 {
		return wrongArity(args[0])
	}

	seconds, err := strconv.ParseFloat(args[2], 64)
	nanoseconds := seconds * float64(time.Second)
	if err != nil || math.IsNaN(seconds) || seconds < 0 || nanoseconds >= float64(math.MaxInt64) {
		return resp.Error(errInvalidTimeout)
	}
	timeout := time.Duration(nanoseconds)
	if seconds > 0 && timeout == 0 {
		timeout = time.Nanosecond
	}

	key := args[1]
	item, popped, err := r.BlockingPopLeft(key, timeout)
	if err != nil {
		return resp.Error(err)
	}
	if !popped {
		return "*-1\r\n"
	}
	return resp.List([]redis.Entry{*redis.StringEntry(key), item})
}

func execLPop(r *redis.Redis, args []string) string {
	if len(args) < 2 || len(args) > 3 {
		return wrongArity(args[0])
	}

	count := 1
	if len(args) == 3 {
		var err error
		count, err = strconv.Atoi(args[2])
		if err != nil {
			return resp.Error(errInvalidInteger)
		}
	}

	var items []redis.Entry
	for range count {
		item, popped := r.PopLeft(args[1])
		if !popped {
			break
		}
		items = append(items, item)
	}

	switch len(items) {
	case 0:
		return resp.NullStr()
	case 1:
		return resp.BulkStr(items[0].String)
	default:
		return resp.List(items)
	}
}
