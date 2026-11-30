package resp

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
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

// Returns the entire parsed array string
func ParseArg(conn net.Conn) []string {
	r := bufio.NewReader(conn)
	n, isArr := parseArrayLen(r)
	args := make([]string, 0)

	if !isArr {
		fmt.Println("Invalid Request")
		return args
	}

	for range n {
		s, err := r.ReadString('\n')
		if err != nil || len(s) == 0 {
			return args
		}
		if !strings.HasSuffix(s, "\r\n") {
			return args
		}
		s = strings.TrimSuffix(s, "\r\n")
		if len(s) < 2 {
			return args
		}
		prefix, rest := s[0], s[1:]

		switch prefix {
		case '$':
			l, err := strconv.Atoi(rest)
			if err != nil || l < 0 {
				return args
			}

			payload := make([]byte, l)
			if _, err := io.ReadFull(r, payload); err != nil {
				return args
			}
			ending := make([]byte, 2)
			if _, err := io.ReadFull(r, ending); err != nil || string(ending) != "\r\n" {
				return args
			}
			args = append(args, string(payload))

		default:
			return args
		}

	}
	return args
}

// Parse reads one command. A zero byte count with no error means the command
// is incomplete.
func Parse(s string) ([]string, int, error) {
	if len(s) == 0 {
		return nil, 0, nil
	}

	count, consumed := 1, 0
	if s[0] == '*' {
		var err error
		count, consumed, err = parseLength(s)
		if err != nil || consumed == 0 {
			return nil, 0, err
		}
	}

	var args []string
	for range count {
		remaining := s[consumed:]
		if len(remaining) == 0 {
			return nil, 0, nil
		}
		if remaining[0] != '$' {
			return nil, 0, fmt.Errorf("expected a RESP bulk string")
		}

		length, headerSize, err := parseLength(remaining)
		if err != nil || headerSize == 0 {
			return nil, 0, err
		}
		body := remaining[headerSize:]
		if length > len(body)-2 {
			return nil, 0, nil
		}
		if body[length:length+2] != "\r\n" {
			return nil, 0, fmt.Errorf("missing CRLF after RESP bulk string")
		}

		args = append(args, body[:length])
		consumed += headerSize + length + 2
	}
	return args, consumed, nil
}

func parseLength(s string) (int, int, error) {
	end := strings.Index(s, "\r\n")
	if end < 0 {
		return 0, 0, nil
	}

	length, err := strconv.Atoi(s[1:end])
	if err != nil || length < 0 {
		return 0, 0, fmt.Errorf("invalid RESP length %q", s[1:end])
	}
	return length, end + 2, nil
}

func BulkStr(s string) string {
	return fmt.Sprintf("$%d\r\n%s\r\n", len(s), s)
}
