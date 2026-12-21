package redis

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"time"
)

type StreamID struct {
	Millis uint64
	Seq    uint64
}

type FieldValue struct {
	Field string
	Value string
}

type StreamRecord struct {
	ID     StreamID
	Fields []FieldValue
}

type StreamT struct {
	entries []StreamRecord
	lastID  StreamID
}

var (
	errInvalidStreamId  = errors.New("ERR Invalid stream ID specified as stream command argument")
	errStreamIdTooSmall = errors.New("ERR The ID specified in XADD is equal or smaller than the target stream top item")
	errStreamIdIsZero   = errors.New("ERR The ID specified in XADD must be greater than 0-0")
	errInvalidPairs     = errors.New("ERR wrong number of arguments for 'xadd' command")
	errStreamIdOverflow = errors.New("ERR The stream has exhausted the last possible ID, unable to add more items")
)

func StreamEntry(id StreamID, values []FieldValue) *Entry {
	entry := &Entry{T: StreamType}
	addStreamEntry(entry, id, values)
	return entry
}

// CreateStream receives key, ID, and field/value arguments without XADD.
func (r *Redis) CreateStream(args []string) (string, error) {
	return r.parseStreamArgs(args)
}

// parseStreamArgs receives key, ID, and field/value arguments without XADD.
func (r *Redis) parseStreamArgs(args []string) (string, error) {
	if len(args) < 4 {
		return "", errInvalidPairs
	}
	values, err := parseKeyValues(args[2:])
	if err != nil {
		return "", err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	key := args[0]
	entry, ok := r.store[key]
	if ok && entry.T != StreamType {
		return "", ErrWrongType
	}
	if !ok {
		entry = &Entry{T: StreamType}
	}

	id, err := parseStreamId(entry, args[1])
	if err != nil {
		return "", err
	}
	if err := validateId(entry, id); err != nil {
		return "", err
	}

	if !ok {
		entry = StreamEntry(id, values)
	} else {
		addStreamEntry(entry, id, values)
	}
	r.store[key] = entry
	return strconv.FormatUint(id.Millis, 10) + "-" + strconv.FormatUint(id.Seq, 10), nil
}

func validateId(entry *Entry, id StreamID) error {
	if id == (StreamID{}) {
		return errStreamIdIsZero
	}
	lastID := entry.Stream.lastID
	if id.Millis < lastID.Millis || (id.Millis == lastID.Millis && id.Seq <= lastID.Seq) {
		return errStreamIdTooSmall
	}
	return nil
}

// addStreamEntry appends a validated record while r.mu is held, or before publication.
func addStreamEntry(entry *Entry, streamId StreamID, records []FieldValue) {
	entry.Stream.entries = append(entry.Stream.entries, StreamRecord{ID: streamId, Fields: records})
	entry.Stream.lastID = streamId
}

func parseKeyValues(kv []string) ([]FieldValue, error) {
	if len(kv) == 0 || len(kv)%2 != 0 {
		return nil, errInvalidPairs
	}
	values := make([]FieldValue, 0, len(kv)/2)
	for i := 0; i < len(kv); i += 2 {
		values = append(values, FieldValue{Field: kv[i], Value: kv[i+1]})
	}
	return values, nil
}

func parseStreamId(entry *Entry, id string) (StreamID, error) {
	lastID := entry.Stream.lastID
	if id == "*" {
		timestamp := max(uint64(time.Now().UnixMilli()), lastID.Millis)
		if timestamp == lastID.Millis && lastID.Seq == math.MaxUint64 {
			if timestamp == math.MaxUint64 {
				return StreamID{}, errStreamIdOverflow
			}
			return StreamID{Millis: timestamp + 1}, nil
		}
		return generateSeqNumber(lastID, timestamp)
	}

	parts := strings.Split(id, "-")
	if len(parts) != 2 {
		return StreamID{}, errInvalidStreamId
	}
	timestamp, err := parseStreamNumber(parts[0])
	if err != nil {
		return StreamID{}, err
	}
	if parts[1] == "*" {
		return generateSeqNumber(lastID, timestamp)
	}
	sequence, err := parseStreamNumber(parts[1])
	if err != nil {
		return StreamID{}, err
	}
	return StreamID{Millis: timestamp, Seq: sequence}, nil
}

func parseStreamNumber(part string) (uint64, error) {
	if part == "" || strings.IndexFunc(part, func(c rune) bool { return c < '0' || c > '9' }) >= 0 {
		return 0, errInvalidStreamId
	}
	value, err := strconv.ParseUint(part, 10, 64)
	if err != nil {
		return 0, errInvalidStreamId
	}
	return value, nil
}

func generateSeqNumber(lastId StreamID, timestamp uint64) (StreamID, error) {
	if lastId.Millis == timestamp {
		if lastId.Seq == math.MaxUint64 {
			return StreamID{}, errStreamIdOverflow
		}
		return StreamID{Millis: timestamp, Seq: lastId.Seq + 1}, nil
	}
	return StreamID{Millis: timestamp}, nil
}

// QueryMultipleStreams receives all stream keys followed by their respective IDs.
// Results retain one slot per key, including streams with no matching records.
func (r *Redis) QueryMultipleStreams(args []string) ([][]StreamRecord, error) {
	if len(args) < 2 || len(args)%2 != 0 {
		return nil, errors.New("ERR wrong number of arguments for 'xread' command")
	}

	num := len(args) / 2
	records := make([][]StreamRecord, num)
	for i, key := range args[:num] {
		result, err := r.QueryStream([]string{key, args[num+i]})
		if err != nil {
			return nil, err
		}
		records[i] = result
	}

	return records, nil
}

func (r *Redis) QueryStream(args []string) ([]StreamRecord, error) {
	if len(args) != 2 {
		return nil, errors.New("ERR wrong number of arguments for 'xread' command")
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	key := args[0]
	entry, ok := r.store[key]
	if ok && entry.T != StreamType {
		return nil, ErrWrongType
	}
	if !ok {
		entry = &Entry{T: StreamType}
	}

	id := args[1]
	front, back, hasSeq := strings.Cut(id, "-")

	timestamp, err := parseStreamNumber(front)
	if err != nil {
		return nil, err
	}
	var seqNum uint64
	if hasSeq {
		seqNum, err = parseStreamNumber(back)
		if err != nil {
			return nil, err
		}
	}

	result := make([]StreamRecord, 0)
	for _, r := range entry.Stream.entries {
		if r.ID.Millis > timestamp || (r.ID.Millis == timestamp && r.ID.Seq > seqNum) {
			result = append(result, r)
		}
	}

	return result, nil
}

func (r *Redis) QueryStreamByRange(args []string) ([]StreamRecord, error) {
	if len(args) != 3 {
		return nil, errors.New("ERR wrong number of arguments for 'xrange' command")
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	key := args[0]
	entry, ok := r.store[key]
	if ok && entry.T != StreamType {
		return nil, ErrWrongType
	}
	if !ok {
		entry = &Entry{T: StreamType}
	}

	startTime, startSeq, endTime, endSeq, err := parseRange(args[1], args[2])
	if err != nil {
		return nil, err
	}

	return queryByRange(entry, startTime, endTime, startSeq, endSeq)
}

func parseRange(startInput string, endInput string) (uint64, uint64, uint64, uint64, error) {
	var err error

	startPart, startSeqPart, hasStartSeq := strings.Cut(startInput, "-")
	endPart, endSeqPart, hasEndSeq := strings.Cut(endInput, "-")

	var startTs uint64
	if startInput != "" && startInput != "-" {
		startTs, err = parseStreamNumber(startPart)
		if err != nil {
			return 0, 0, 0, 0, err
		}
	} else {
		hasStartSeq = false
	}

	var endTs uint64
	if endInput != "" && endInput != "+" {
		endTs, err = parseStreamNumber(endPart)
		if err != nil {
			return 0, 0, 0, 0, err
		}
	} else {
		endTs = math.MaxUint64
		hasEndSeq = false
	}

	startSeq, endSeq := uint64(0), uint64(math.MaxUint64)
	if hasStartSeq {
		startSeq, err = parseStreamNumber(startSeqPart)
		if err != nil {
			return 0, 0, 0, 0, err
		}
	}
	if hasEndSeq {
		endSeq, err = parseStreamNumber(endSeqPart)
		if err != nil {
			return 0, 0, 0, 0, err
		}
	}
	return startTs, startSeq, endTs, endSeq, nil
}

func queryByRange(entry *Entry, startTime uint64, endTime uint64, startSeq uint64, endSeq uint64) ([]StreamRecord, error) {
	result := make([]StreamRecord, 0)
	for _, e := range entry.Stream.entries {
		// The parsed stream ID already contains the timestamp.
		timestamp := e.ID.Millis
		seqNum := e.ID.Seq

		// Entries are ordered, so stop once the ID exceeds end.
		if timestamp > endTime || (timestamp == endTime && seqNum > endSeq) {
			return result, nil
		}

		// Include IDs at or after start.
		if timestamp > startTime || (timestamp == startTime && seqNum >= startSeq) {
			result = append(result, e)
		}
	}

	return result, nil
}
