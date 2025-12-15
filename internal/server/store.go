package server

import (
	"os"
	"path/filepath"
	"sync"
	"time"
)

type fileEntry struct {
	Filename string
	Path     string
	Data     []byte
	Created  time.Time
}

type fileStore struct {
	mu   sync.Mutex
	data map[string]fileEntry
	ttl  time.Duration
}

func newFileStore(ttl time.Duration) *fileStore {
	return &fileStore{
		data: map[string]fileEntry{},
		ttl:  ttl,
	}
}

func (s *fileStore) put(id string, e fileEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[id] = e
}

func (s *fileStore) get(id string) (fileEntry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.data[id]
	return e, ok
}

func (s *fileStore) delete(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.data, id)
}

func (s *fileStore) cleanupLoop(stop <-chan struct{}) {
	t := time.NewTicker(2 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			now := time.Now()
			s.mu.Lock()
			for id, e := range s.data {
				if now.Sub(e.Created) > s.ttl {
					delete(s.data, id)
					if e.Path != "" {
						_ = os.Remove(e.Path)
					}
				}
			}
			s.mu.Unlock()
		}
	}
}

func ensureDir(dir string) error {
	return os.MkdirAll(dir, 0o755)
}

func writeFile(dir, filename string, data []byte) (string, error) {
	if dir == "" {
		return "", nil
	}
	if err := ensureDir(dir); err != nil {
		return "", err
	}
	path := filepath.Join(dir, filename)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", err
	}
	return path, nil
}
