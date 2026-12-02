package redis

func (r *Redis) CreateStream(key string) {
	r.store[key] = StreamEntry()
}
