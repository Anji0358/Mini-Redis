package store

type store struct {
	data map[string]string
}

func NewStore() *store {
	return &store{
		data: make(map[string]string),
	}
}

func (s *store) Set(key string, value string) {
	s.data[key] = value
}

func (s *store) Get(key string) (value string, ok bool) {
	value, ok = s.data[key]
	return value, ok
}
