package redis

import (
	"errors"
	"log"
	"slices"
	"sync"
	"time"
)

type EntryType string 

const (
	StringType EntryType = "string" 
	ListType EntryType = "list"
	StreamType EntryType = "stream"
	NoneType EntryType = "none"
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

func StreamEntry() *Entry {
	return &Entry{T: StreamType}
}

func SingleListEntry(e Entry) *Entry {
	return ListEntry([]Entry{e})
}

type Redis struct {
	mu        sync.RWMutex
	store     map[string]*Entry
	blockReqs map[string][]chan Entry
}

func New() *Redis {
	return &Redis{
		store:     make(map[string]*Entry),
		blockReqs: make(map[string][]chan Entry),
	}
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

func (r *Redis) PushToList(key string, values ...string) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	entry, ok := r.store[key]
	if !ok {
		entry = ListEntry(nil)
	} else if entry.T != ListType {
		return 0, ErrWrongType
	}

	for _, value := range values {
		entry.List = append(entry.List, *StringEntry(value))
	}
	return r.finishListPush(key, entry), nil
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
	return r.finishListPush(key, entry), nil
}

// finishListPush stores the list and serves waiting clients while r.mu is held.
func (r *Redis) finishListPush(key string, entry *Entry) int {
	length := len(entry.List)
	if length == 0 {
		return 0
	}
	r.store[key] = entry

	queue := r.blockReqs[key]
	for len(queue) > 0 && len(entry.List) > 0 {
		waiter := queue[0]
		queue[0] = nil
		queue = queue[1:]
		waiter <- r.removeListHead(key, entry)
	}
	r.setBlockedRequests(key, queue)
	return length
}

// setBlockedRequests updates the queue while r.mu is held.
func (r *Redis) setBlockedRequests(key string, queue []chan Entry) {
	if len(queue) == 0 {
		delete(r.blockReqs, key)
		return
	}
	r.blockReqs[key] = queue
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

// PopLeft returns immediately with the first item, if one exists.
func (r *Redis) PopLeft(key string) (Entry, bool) {
	r.mu.Lock()
	item, popped, err := r.popLeftLocked(key)
	r.mu.Unlock()
	if err != nil {
		log.Println(err)
	}
	return item, popped
}

// popLeftLocked checks the key and pops an item. The caller must hold r.mu.
func (r *Redis) popLeftLocked(key string) (Entry, bool, error) {
	entry, ok := r.store[key]
	if !ok {
		return Entry{}, false, nil
	}
	if entry.T != ListType {
		return Entry{}, false, ErrWrongType
	}
	if len(entry.List) == 0 {
		return Entry{}, false, nil
	}
	return r.removeListHead(key, entry), true, nil
}

// removeListHead removes the first item from a nonempty list while r.mu is held.
func (r *Redis) removeListHead(key string, entry *Entry) Entry {
	item := entry.List[0]
	entry.List[0] = Entry{}
	entry.List = entry.List[1:]
	if len(entry.List) == 0 {
		delete(r.store, key)
	}
	return item
}

func (r *Redis) BlockingPopLeft(key string, timeout time.Duration) (Entry, bool, error) {
	r.mu.Lock()
	item, popped, err := r.popLeftLocked(key)
	if popped || err != nil {
		r.mu.Unlock()
		return item, popped, err
	}

	waiter := make(chan Entry, 1)
	r.blockReqs[key] = append(r.blockReqs[key], waiter)
	r.mu.Unlock()

	if timeout == 0 {
		return <-waiter, true, nil
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case item := <-waiter:
		return item, true, nil
	case <-timer.C:
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	queue := r.blockReqs[key]
	index := slices.Index(queue, waiter)
	if index < 0 {
		// A push already claimed this waiter and sent its item.
		return <-waiter, true, nil
	}
	r.setBlockedRequests(key, slices.Delete(queue, index, index+1))
	return Entry{}, false, nil
}

func (r *Redis) GetType(key string) EntryType{
	r.mu.RLock()
	defer r.mu.RUnlock()
	entry, ok := r.store[key]

	if !ok {
		return NoneType
	}

	return entry.T
}

