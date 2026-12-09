package resp

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/codecrafters-io/redis-starter-go/app/internal/redis"
)

func parseArrayLen(r *bufio.Reader) (int, bool) {
	s, err := r.ReadString('\n')
	if err != nil || len(s) == 0 {
		return 0, false
	}
	if !strings.HasSuffix(s, "\r\n") {
		return 0, false
	}
	s = strings.TrimSuffix(s, "\r\n")
	if len(s) < 2 || s[0] != '*' {
		return 0, false
	}

	l, err := strconv.Atoi(s[1:])
	if err != nil || l < 0 {
		return 0, false
	}
	return l, true
}

func ParseArg(r *bufio.Reader) []string {
	n, isArr := parseArrayLen(r)
	args := make([]string, 0)

	if !isArr {
		return nil
	}

	for range n {
		s, err := r.ReadString('\n')
		if err != nil || len(s) == 0 {
			return nil
		}
		if !strings.HasSuffix(s, "\r\n") {
			return nil
		}
		s = strings.TrimSuffix(s, "\r\n")
		if len(s) < 2 {
			return nil
		}
		prefix, rest := s[0], s[1:]

		switch prefix {
		case '$':
			l, err := strconv.Atoi(rest)
			if err != nil || l < 0 {
				return nil
			}

			payload := make([]byte, l)
			if _, err := io.ReadFull(r, payload); err != nil {
				return nil
			}
			ending := make([]byte, 2)
			if _, err := io.ReadFull(r, ending); err != nil || string(ending) != "\r\n" {
				return nil
			}
			args = append(args, string(payload))

		default:
			return nil
		}

	}
	return args
}

func BulkStr(s string) string {
	return fmt.Sprintf("$%d\r\n%s\r\n", len(s), s)
}

func SimpleStr(s string) string {
	return fmt.Sprintf("+%s\r\n", s)
}

func Integer(i int) string {
	return fmt.Sprintf(":%d\r\n", i)
}

func Error(err error) string {
	// RESP simple errors must fit on one line.
	message := strings.NewReplacer("\r", " ", "\n", " ").Replace(err.Error())
	return "-" + message + "\r\n"
}

func NullStr() string {
	return "$-1\r\n"
}

// Array combines already encoded RESP values, including nested arrays.
func Array(items []string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "*%d\r\n", len(items))
	for _, item := range items {
		sb.WriteString(item)
	}
	return sb.String()
}

func List(items []redis.Entry) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "*%d\r\n", len(items))

	for _, item := range items {
		switch item.T {
		case redis.ListType:
			sb.WriteString(List(item.List))

		case redis.StringType:
			sb.WriteString(BulkStr(item.String))

		}
	}

	return sb.String()
}
