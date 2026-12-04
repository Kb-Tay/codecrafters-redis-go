package redis

import (
	"errors"
	"strconv"
	"strings"
)

type StreamT struct {
	id            []string
	pairs         map[string]map[string]string
	lastTimeStamp uint64
	lastSeqNum    uint64
}

var (
	errInvalidStreamId  = errors.New("ERR Invalid stream ID specified as stream command argument")
	errStreamIdTooSmall = errors.New("ERR The ID specified in XADD is equal or smaller than the target stream top item")
	errStreamIdIsZero   = errors.New("ERR The ID specified in XADD must be greater than 0-0")
	errInvalidPairs     = errors.New("ERR wrong number of arguments for 'xadd' command")
)

func StreamEntry(id string, keyVals [][]string) *Entry {
	pairs := make(map[string]string, len(keyVals))
	for _, pair := range keyVals {
		if len(pair) == 2 {
			pairs[pair[0]] = pair[1]
		}
	}
	parts := strings.SplitN(id, "-", 2)
	var timestamp, sequence uint64
	if len(parts) == 2 {
		timestamp, _ = strconv.ParseUint(parts[0], 10, 64)
		sequence, _ = strconv.ParseUint(parts[1], 10, 64)
	}
	return &Entry{T: StreamType, Stream: StreamT{
		id:            []string{id},
		pairs:         map[string]map[string]string{id: pairs},
		lastTimeStamp: timestamp,
		lastSeqNum:    sequence,
	}}
}

// CreateStream appends an explicit ID and its field/value pairs to a stream.
func (r *Redis) CreateStream(key string, id string, keyVals ...[]string) (string, error) {
	parts := strings.Split(id, "-")
	if len(parts) != 2 {
		return "", errInvalidStreamId
	}
	for _, part := range parts {
		if part == "" || strings.IndexFunc(part, func(c rune) bool { return c < '0' || c > '9' }) >= 0 {
			return "", errInvalidStreamId
		}
	}
	timestamp, timeErr := strconv.ParseUint(parts[0], 10, 64)
	seqNum, seqErr := strconv.ParseUint(parts[1], 10, 64)
	if timeErr != nil || seqErr != nil {
		return "", errInvalidStreamId
	}
	if timestamp == 0 && seqNum == 0 {
		return "", errStreamIdIsZero
	}
	for _, pair := range keyVals {
		if len(pair) != 2 {
			return "", errInvalidPairs
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	entry, ok := r.store[key]
	if ok {
		if entry.T != StreamType {
			return "", ErrWrongType
		}
		if timestamp < entry.Stream.lastTimeStamp || (timestamp == entry.Stream.lastTimeStamp && seqNum <= entry.Stream.lastSeqNum) {
			return "", errStreamIdTooSmall
		}
	}

	newEntry := StreamEntry(id, keyVals)
	if !ok {
		r.store[key] = newEntry
	} else {
		entry.Stream.id = append(entry.Stream.id, id)
		entry.Stream.pairs[id] = newEntry.Stream.pairs[id]
		entry.Stream.lastTimeStamp = timestamp
		entry.Stream.lastSeqNum = seqNum
	}
	return id, nil
}
