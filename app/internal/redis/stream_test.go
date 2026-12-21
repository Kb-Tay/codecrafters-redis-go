package redis

import (
	"errors"
	"math"
	"reflect"
	"sync"
	"testing"
	"time"
)

func TestStreamPreservesRecordsAndFields(t *testing.T) {
	r := New()
	args := []string{"events", "1-0", "a", "first value", "b", "", "a", "last value"}
	if _, err := r.CreateStream(args); err != nil {
		t.Fatal(err)
	}
	args[3] = "changed"
	if _, err := r.CreateStream([]string{"events", "2-0", "next", "record"}); err != nil {
		t.Fatal(err)
	}
	want := []StreamRecord{
		{ID: StreamID{1, 0}, Fields: []FieldValue{{"a", "first value"}, {"b", ""}, {"a", "last value"}}},
		{ID: StreamID{2, 0}, Fields: []FieldValue{{"next", "record"}}},
	}
	stream := r.store["events"].Stream
	if !reflect.DeepEqual(stream.entries, want) || stream.lastID != (StreamID{2, 0}) {
		t.Fatalf("stored stream = %#v, want records %#v and last ID 2-0", stream, want)
	}
}

func TestStreamRejectsInvalidInputWithoutMutation(t *testing.T) {
	tests := []struct {
		id     string
		fields []string
		want   error
	}{
		{"bad", []string{"f", "v"}, errInvalidStreamId},
		{"1", []string{"f", "v"}, errInvalidStreamId},
		{"1-", []string{"f", "v"}, errInvalidStreamId},
		{"-1", []string{"f", "v"}, errInvalidStreamId},
		{"+1-0", []string{"f", "v"}, errInvalidStreamId},
		{"1-2-3", []string{"f", "v"}, errInvalidStreamId},
		{"18446744073709551616-0", []string{"f", "v"}, errInvalidStreamId},
		{"1-18446744073709551616", []string{"f", "v"}, errInvalidStreamId},
		{"0-0", []string{"f", "v"}, errStreamIdIsZero},
		{"3-0", nil, errInvalidPairs},
		{"3-0", []string{"f"}, errInvalidPairs},
		{"3-0", []string{"f", "v", "extra"}, errInvalidPairs},
	}
	for _, tc := range tests {
		t.Run(tc.id, func(t *testing.T) {
			r := New()
			for _, existing := range []bool{false, true} {
				if existing {
					if _, err := r.CreateStream([]string{"events", "2-0", "f", "original"}); err != nil {
						t.Fatal(err)
					}
				}
				if _, err := r.CreateStream(append([]string{"events", tc.id}, tc.fields...)); !errors.Is(err, tc.want) {
					t.Fatalf("error = %v, want %v", err, tc.want)
				}
				entry, found := r.store["events"]
				if found != existing {
					t.Fatalf("key exists = %v, want %v", found, existing)
				}
				if existing && (len(entry.Stream.entries) != 1 || entry.Stream.lastID != (StreamID{2, 0})) {
					t.Fatalf("rejected append changed stream: %#v", entry.Stream)
				}
			}
		})
	}
}

func TestStreamGeneratedIDs(t *testing.T) {
	r := New()
	for _, tc := range []struct{ id, want string }{
		{"0-*", "0-1"},
		{"0-*", "0-2"},
		{"1-*", "1-0"},
		{"1-*", "1-1"},
		{"1-9", "1-9"},
		{"1-*", "1-10"},
		{"2-*", "2-0"},
	} {
		got, err := r.CreateStream([]string{"events", tc.id, "f", "v"})
		if err != nil || got != tc.want {
			t.Fatalf("XADD %s = %q, %v; want %s", tc.id, got, err, tc.want)
		}
	}
	for _, id := range []string{"2-0", "1-99", "1-*"} {
		if _, err := r.CreateStream([]string{"events", id, "f", "v"}); !errors.Is(err, errStreamIdTooSmall) {
			t.Fatalf("XADD %s error = %v, want %v", id, err, errStreamIdTooSmall)
		}
	}

	before := uint64(time.Now().UnixMilli())
	if _, err := r.CreateStream([]string{"automatic", "*", "f", "v"}); err != nil {
		t.Fatal(err)
	}
	id := r.store["automatic"].Stream.lastID
	if id.Millis < before || id.Millis > uint64(time.Now().UnixMilli()) {
		t.Fatalf("generated timestamp %d is outside current time interval", id.Millis)
	}

	// A future explicit ID must remain the lower bound when generating IDs.
	if _, err := r.CreateStream([]string{"future", "18446744073709551615-0", "f", "v"}); err != nil {
		t.Fatal(err)
	}
	if got, err := r.CreateStream([]string{"future", "*", "f", "v"}); err != nil || got != "18446744073709551615-1" {
		t.Fatalf("generated future ID = %q, %v", got, err)
	}
}

func TestStreamSequenceOverflow(t *testing.T) {
	r := New()
	if _, err := r.CreateStream([]string{"events", "1-18446744073709551615", "f", "v"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.CreateStream([]string{"events", "1-*", "f", "v"}); err == nil {
		t.Fatal("expected sequence overflow to be rejected")
	}
	if len(r.store["events"].Stream.entries) != 1 {
		t.Fatal("overflow appended a record")
	}
	if _, err := r.CreateStream([]string{"full", "18446744073709551615-18446744073709551615", "f", "v"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.CreateStream([]string{"full", "*", "f", "v"}); !errors.Is(err, errStreamIdOverflow) {
		t.Fatalf("error = %v, want %v", err, errStreamIdOverflow)
	}
	if r.store["full"].Stream.lastID != (StreamID{math.MaxUint64, math.MaxUint64}) {
		t.Fatal("overflow changed last ID")
	}
}

func TestConcurrentStreamAppends(t *testing.T) {
	r := New()
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			if _, err := r.CreateStream([]string{"events", "1-*", "f", "v"}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	stream := r.store["events"].Stream
	if len(stream.entries) != 50 {
		t.Fatalf("record count = %d, want 50", len(stream.entries))
	}
	for i, record := range stream.entries {
		if record.ID != (StreamID{1, uint64(i)}) {
			t.Fatalf("record %d ID = %v", i, record.ID)
		}
	}
}

func TestQueryStreamRange(t *testing.T) {
	r := New()
	for _, id := range []string{"1-0", "2-0", "2-9", "3-0", "4-0"} {
		if _, err := r.CreateStream([]string{"events", id, "field", "value"}); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		start, end string
		want       []StreamID
	}{
		{"2", "3", []StreamID{{2, 0}, {2, 9}, {3, 0}}},
		{"", "2", []StreamID{{1, 0}, {2, 0}, {2, 9}}},
		{"-", "2", []StreamID{{1, 0}, {2, 0}, {2, 9}}},
		{"-", "2-0", []StreamID{{1, 0}, {2, 0}}},
		{"2", "+", []StreamID{{2, 0}, {2, 9}, {3, 0}, {4, 0}}},
		{"2-9", "2-0", nil},
		{"2-9", "2-9", []StreamID{{2, 9}}},
		{"2-1", "3-0", []StreamID{{2, 9}, {3, 0}}},
		{"2-9", "3", []StreamID{{2, 9}, {3, 0}}},
		{"2", "2-0", []StreamID{{2, 0}}},
		{"1-99", "3-0", []StreamID{{2, 0}, {2, 9}, {3, 0}}},
		{"1", "1-99", []StreamID{{1, 0}}},
		{"0", "0", nil},
		{"5", "9", nil},
		{"3", "2", nil},
	} {
		records, err := r.QueryStreamByRange([]string{"events", tc.start, tc.end})
		if err != nil {
			t.Fatal(err)
		}
		var ids []StreamID
		for _, record := range records {
			ids = append(ids, record.ID)
		}
		if !reflect.DeepEqual(ids, tc.want) {
			t.Errorf("range %s to %s = %v, want %v", tc.start, tc.end, ids, tc.want)
		}
	}
	if records, err := r.QueryStreamByRange([]string{"missing", "1", "3"}); err != nil || len(records) != 0 {
		t.Fatalf("missing stream = %v, %v", records, err)
	}
	if _, exists := r.store["missing"]; exists {
		t.Fatal("query created a missing stream")
	}
	r.Set("string", "value", 0)
	if _, err := r.QueryStreamByRange([]string{"string", "1", "3"}); !errors.Is(err, ErrWrongType) {
		t.Fatalf("wrong-type error = %v", err)
	}
	for _, args := range [][]string{
		nil, {"events"}, {"events", "bad", "3"}, {"events", "1", "bad"},
		{"events", "1-", "3"}, {"events", "1", "3-bad"},
		{"events", "1-2-3", "3"}, {"events", "1", "3-18446744073709551616"},
	} {
		if _, err := r.QueryStreamByRange(args); err == nil {
			t.Errorf("expected error for %q", args)
		}
	}
}

func TestQueryMultipleStreams(t *testing.T) {
	r := New()
	for _, args := range [][]string{
		{"first-stream", "1-0", "f", "first"},
		{"first-stream", "2-0", "f", "second"},
		{"second-stream", "3-0", "f", "third"},
	} {
		if _, err := r.CreateStream(args); err != nil {
			t.Fatal(err)
		}
	}

	got, err := r.QueryMultipleStreams([]string{
		"second-stream", "missing", "first-stream", "first-stream",
		"0-0", "0", "1", "2-0",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := [][]StreamRecord{
		{{ID: StreamID{3, 0}, Fields: []FieldValue{{"f", "third"}}}},
		{},
		{{ID: StreamID{2, 0}, Fields: []FieldValue{{"f", "second"}}}},
		{},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("records = %#v, want %#v", got, want)
	}
	if _, exists := r.store["missing"]; exists {
		t.Fatal("query created a missing stream")
	}

	got, err = r.QueryMultipleStreams([]string{"second-stream", "0"})
	if err != nil || !reflect.DeepEqual(got, want[:1]) {
		t.Fatalf("single stream = %#v, %v; want %#v", got, err, want[:1])
	}

	r.Set("string", "value", 0)
	for _, tc := range []struct {
		args []string
		want error
	}{
		{[]string{"first-stream", "second-stream", "0", "bad"}, errInvalidStreamId},
		{[]string{"first-stream", "missing", "0", "1-"}, errInvalidStreamId},
		{[]string{"first-stream", "string", "0", "0"}, ErrWrongType},
	} {
		if records, err := r.QueryMultipleStreams(tc.args); records != nil || !errors.Is(err, tc.want) {
			t.Errorf("query %q = %#v, %v; want nil, %v", tc.args, records, err, tc.want)
		}
	}
	for _, args := range [][]string{nil, {}, {"first-stream"}, {"first-stream", "second-stream", "0"}} {
		if records, err := r.QueryMultipleStreams(args); records != nil || err == nil {
			t.Errorf("query %q = %#v, %v; want nil and an arity error", args, records, err)
		}
	}
}

func TestQueryStreamAfterID(t *testing.T) {
	r := New()
	for _, id := range []string{"1-9", "2-0", "2-1", "3-0"} {
		if _, err := r.CreateStream([]string{"events", id, "f", "v"}); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		id   string
		want []StreamID
	}{
		{"1-9", []StreamID{{2, 0}, {2, 1}, {3, 0}}},
		{"2-0", []StreamID{{2, 1}, {3, 0}}},
		{"2", []StreamID{{2, 1}, {3, 0}}},
		{"2-1", []StreamID{{3, 0}}},
		{"3-0", nil},
	} {
		records, err := r.QueryStream([]string{"events", tc.id})
		if err != nil {
			t.Fatal(err)
		}
		var ids []StreamID
		for _, record := range records {
			ids = append(ids, record.ID)
		}
		if !reflect.DeepEqual(ids, tc.want) {
			t.Errorf("after %s = %v, want %v", tc.id, ids, tc.want)
		}
	}
	for _, args := range [][]string{nil, {"events"}, {"events", ""}, {"events", "1-bad"}, {"events", "-1"}} {
		if _, err := r.QueryStream(args); err == nil {
			t.Errorf("expected error for %q", args)
		}
	}
}
