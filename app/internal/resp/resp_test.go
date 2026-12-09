package resp

import "testing"

func TestArray(t *testing.T) {
	for _, tc := range []struct {
		name  string
		items []string
		want  string
	}{
		{"empty", nil, "*0\r\n"},
		{"mixed", []string{BulkStr("é"), Integer(7), NullStr()}, "*3\r\n$2\r\né\r\n:7\r\n$-1\r\n"},
		{"nested", []string{BulkStr("id"), Array([]string{BulkStr("field"), BulkStr("value")})}, "*2\r\n$2\r\nid\r\n*2\r\n$5\r\nfield\r\n$5\r\nvalue\r\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Array(tc.items); got != tc.want {
				t.Fatalf("Array = %q, want %q", got, tc.want)
			}
		})
	}
}
