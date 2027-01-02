package util

import (
	"encoding/json"
	"fmt"
	"sync"
)

type HashMap[K comparable, V any] struct {
	inner map[K]V
	rw    sync.RWMutex
}

func NewHashMap[K comparable, V any]() *HashMap[K, V] {
	return &HashMap[K, V]{
		inner: make(map[K]V),
	}
}

func (h *HashMap[K, V]) UnmarshalJSON(b []byte) error {
	var decoded map[K]V
	if err := json.Unmarshal(b, &decoded); err != nil {
		return err
	}
	if decoded == nil {
		decoded = make(map[K]V)
	}

	h.rw.Lock()
	defer h.rw.Unlock()

	h.inner = decoded
	return nil
}

func (h *HashMap[K, V]) MarshalJSON() ([]byte, error) {
	h.rw.RLock()
	defer h.rw.RUnlock()

	return json.Marshal(h.inner)
}

func (h *HashMap[K, V]) Store(k K, v V) {
	h.rw.Lock()
	defer h.rw.Unlock()

	h.inner[k] = v
}

func (h *HashMap[K, V]) Exist(k K) bool {
	h.rw.RLock()
	defer h.rw.RUnlock()

	_, ok := h.inner[k]
	return ok
}

func (h *HashMap[K, V]) NotExist(k K) bool {
	return !h.Exist(k)
}

func (h *HashMap[K, V]) Load(k K) (V, bool) {
	h.rw.RLock()
	defer h.rw.RUnlock()

	v, ok := h.inner[k]
	return v, ok
}

// LoadOrStore returns the existing value for the key if present. Otherwise it
// stores and returns the given value under one write lock so callers do not need
// an external lock around a load-then-store sequence.
func (h *HashMap[K, V]) LoadOrStore(k K, v V) (actual V, loaded bool) {
	h.rw.Lock()
	defer h.rw.Unlock()

	actual, loaded = h.inner[k]
	if loaded {
		return actual, true
	}

	h.inner[k] = v
	return v, false
}

// Compute atomically reads and updates one entry. Returning keep=false removes it.
// The callback runs under the map's write lock: keep it short and never call this
// map's methods from it. Use this for compound operations instead of external locks.
func (h *HashMap[K, V]) Compute(k K, update func(value V, exists bool) (next V, keep bool)) {
	h.rw.Lock()
	defer h.rw.Unlock()
	value, exists := h.inner[k]
	next, keep := update(value, exists)
	if keep {
		h.inner[k] = next
	} else {
		delete(h.inner, k)
	}
}

func (h *HashMap[K, V]) Keys() []K {
	h.rw.RLock()
	defer h.rw.RUnlock()

	keys := make([]K, 0, len(h.inner))
	for k := range h.inner {
		keys = append(keys, k)
	}
	return keys
}

func (h *HashMap[K, V]) Clear() {
	h.rw.Lock()
	defer h.rw.Unlock()

	h.inner = make(map[K]V)
}

func (h *HashMap[K, V]) Delete(k K) {
	h.rw.Lock()
	defer h.rw.Unlock()

	delete(h.inner, k)
}

// LoadAndDelete atomically removes the key and returns its previous value, if any.
func (h *HashMap[K, V]) LoadAndDelete(k K) (value V, loaded bool) {
	h.rw.Lock()
	defer h.rw.Unlock()

	value, loaded = h.inner[k]
	if loaded {
		delete(h.inner, k)
	}
	return value, loaded
}

func (h *HashMap[K, V]) Len() (length int) {
	h.rw.RLock()
	defer h.rw.RUnlock()

	return len(h.inner)
}

func (h *HashMap[K, V]) MustLoad(k K) V {
	v, ok := h.Load(k)
	if !ok {
		panic(fmt.Sprintf("key %v not exist", k))
	}
	return v
}

func (h *HashMap[K, V]) Range(f func(K, V) bool) {
	h.rw.RLock()
	defer h.rw.RUnlock()

	for k, v := range h.inner {
		if !f(k, v) {
			break
		}
	}
}

func (h *HashMap[K, V]) FilterList(f func(K, V) bool) []V {
	h.rw.RLock()
	defer h.rw.RUnlock()

	var list []V
	for k, v := range h.inner {
		if f(k, v) {
			list = append(list, v)
		}
	}

	return list
}

func (h *HashMap[K, V]) String() (s string) {
	h.Range(func(k K, v V) bool {
		s += fmt.Sprintf("{%+v:%+v}, ", k, v)
		return true
	})

	return s
}

func (h *HashMap[K, V]) ToMap() (m map[K]V) {
	h.rw.RLock()
	defer h.rw.RUnlock()

	m = make(map[K]V, len(h.inner))
	for k, v := range h.inner {
		m[k] = v
	}

	return m
}
