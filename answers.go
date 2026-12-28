package main

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
)

// answersKept is how many answers of the calculator the app remembers. An answer is a few KB.
const answersKept = 400

// answers remembers what the calculator said, also after the app closes. The same question has the same answer until
// the calculator itself changes, so the app opens without starting it and a second look at an item is instant.
type answers struct {
	Engine string
	Known  map[string]json.RawMessage
	Order  []string // the longest unused first
	path   string
	dirty  bool
}

func readAnswers(path, engine string) *answers {
	s := &answers{Engine: engine, Known: map[string]json.RawMessage{}, path: path}
	f, err := os.Open(path)
	if err != nil {
		return s
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	var got answers
	if err != nil || json.NewDecoder(z).Decode(&got) != nil || got.Engine != engine || len(got.Known) != len(got.Order) {
		return s
	}
	for _, k := range got.Order {
		if got.Known[k] == nil {
			return s
		}
	}
	if got.Known != nil {
		s.Known, s.Order = got.Known, got.Order
	}
	return s
}

// questionKey is the same for the same question. json.Marshal sorts the names.
func questionKey(question map[string]any) string {
	b, err := json.Marshal(question)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:12])
}

func (s *answers) get(key string) json.RawMessage {
	b := s.Known[key]
	if i := slices.Index(s.Order, key); i >= 0 {
		s.Order = append(slices.Delete(s.Order, i, i+1), key)
	}
	return b
}

func (s *answers) put(key string, answer json.RawMessage) {
	if key == "" {
		return
	}
	if s.Known[key] == nil {
		s.Order = append(s.Order, key)
	}
	s.Known[key], s.dirty = answer, true
	for len(s.Order) > answersKept {
		delete(s.Known, s.Order[0])
		s.Order = slices.Delete(s.Order, 0, 1)
	}
}

// save writes the answers once there are new ones. Losing them only costs time, so a failure is no problem.
func (s *answers) save() {
	if !s.dirty {
		return
	}
	s.dirty = false
	f, err := os.CreateTemp(filepath.Dir(s.path), "answers-*")
	if err != nil {
		return
	}
	z := gzip.NewWriter(f)
	err = json.NewEncoder(z).Encode(s)
	if z.Close() != nil || f.Close() != nil || err != nil || os.Rename(f.Name(), s.path) != nil {
		os.Remove(f.Name())
	}
}
