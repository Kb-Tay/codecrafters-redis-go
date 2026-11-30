package redis

import (
	"time"
)

type Redis struct {
	store map[string]string
	list_store map[string][]string
}

func New() *Redis {
	s := Redis{store: make(map[string]string), list_store: make(map[string][]string)}
	return &s
}

func (r *Redis) Set(key string, value string) {
	r.store[key] = value
}

func (r *Redis) SetTtl(key string, ttl time.Duration) {
	time.AfterFunc(ttl, func() {
		delete(r.store, key)	
	})
}

func (r *Redis) Get(key string) (string, bool) {
	v, ok := r.store[key]
	return v, ok
}

func (r *Redis) PushToList(k string, e string) int {
	_, ok := r.list_store[k]

	if !ok {
		r.list_store[k] = make([]string, 0)
	} 

	r.list_store[k] = append(r.list_store[k], e)

	return len(r.list_store[k])
}
