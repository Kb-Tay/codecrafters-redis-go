package redis

type StreamT struct {
	id string
	pairs map[string]string
}

func StreamEntry(id string, keyVals [][]string) *Entry {
	s := StreamT{
		id: id,
	}
	return &Entry{T: StreamType, Stream: s}

}

func (r *Redis) CreateStream(key string, id string) {
	r.store[key] = StreamEntry(id, nil)
}
