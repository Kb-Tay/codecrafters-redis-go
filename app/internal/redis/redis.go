package redis

import (
	"errors"
	"log"
	"slices"
	"sync"
	"time"
)

type EntryType int

const (
	StringType EntryType = iota
	ListType
)

var ErrWrongType = errors.New("WRONGTYPE Operation against a key holding the wrong kind of value")
var ErrKeyNotFound = errors.New("Invalid Key")

type Entry struct {
	T      EntryType
	String string
	List   []Entry
}

func StringEntry(s string) *Entry {
	return &Entry{T: StringType, String: s}
}

func ListEntry(l []Entry) *Entry {
	return &Entry{T: ListType, List: l}
}

func SingleListEntry(e Entry) *Entry {
	return ListEntry([]Entry{e})
}

type Redis struct {
	mu    sync.RWMutex
	store map[string]*Entry
}

func New() *Redis {
	return &Redis{store: make(map[string]*Entry)}
}

func (r *Redis) Set(key, value string, ttl time.Duration) {
	entry := StringEntry(value)
	r.mu.Lock()
	defer r.mu.Unlock()

	r.store[key] = entry
	if ttl > 0 {
		time.AfterFunc(ttl, func() {
			r.mu.Lock()
			defer r.mu.Unlock()
			if r.store[key] == entry {
				delete(r.store, key)
			}
		})
	}
}

func (r *Redis) Get(key string) (string, bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	entry, ok := r.store[key]
	if !ok {
		return "", false, nil
	}
	if entry.T != StringType {
		return "", false, ErrWrongType
	}
	return entry.String, true, nil
}

func (r *Redis) PushToList(key, value string) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	element := *StringEntry(value)
	entry, ok := r.store[key]
	if !ok {
		r.store[key] = SingleListEntry(element)
		return 1, nil
	}
	if entry.T != ListType {
		return 0, ErrWrongType
	}

	entry.List = append(entry.List, element)
	return len(entry.List), nil
}

func (r *Redis) PrependToList(key string, values []string) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	entry, ok := r.store[key]
	if !ok {
		entry = ListEntry(nil)
	} else if entry.T != ListType {
		return 0, ErrWrongType
	}
	if len(values) == 0 {
		return len(entry.List), nil
	}

	entries := make([]Entry, 0, len(values)+len(entry.List))
	for _, value := range slices.Backward(values) {
		entries = append(entries, *StringEntry(value))
	}
	entry.List = append(entries, entry.List...)
	r.store[key] = entry
	return len(entry.List), nil
}

func (r *Redis) GetElements(key string, start, end int) ([]Entry, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	entry, ok := r.store[key]
	if !ok {
		return nil, nil
	}
	if entry.T != ListType {
		return nil, ErrWrongType
	}

	length := len(entry.List)
	if start < 0 {
		start = max(0, length+start)
	}
	if end < 0 {
		end += length
	}
	end = min(end, length-1)
	if start > end {
		return nil, nil
	}

	return slices.Clone(entry.List[start : end+1]), nil
}

func (r *Redis) GetListLength(key string) int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	
	entry, ok := r.store[key]

	if !ok {
		return 0
	}

	if entry.T != ListType {
		log.Println(ErrWrongType)
	}

	return len(entry.List)
}

// Returns Entry and true if it removes an element
func (r* Redis) PopLeft(key string) (Entry, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	entry, ok := r.store[key]

	if !ok {
		return Entry{}, false
	}

	if entry.T != ListType {
		log.Println(ErrWrongType)
		return Entry{}, false
	}

	ele := entry.List[0]
	entry.List = entry.List[1:]
	
	return ele, true
}

