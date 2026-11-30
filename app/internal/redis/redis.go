package redis

import (
	"log"
	"time"
)

type Redis struct {
	store map[string]string
	list []string
}

func New() *Redis {
	s := Redis{store: make(map[string]string), list: make([]string, 0)}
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

func (r *Redis) PushToList(e string) int {
	r.list = append(r.list, e)
	log.Println(r.list)
	return len(r.list)
}
