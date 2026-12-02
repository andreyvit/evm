package values

import "context"

// Map stores immutable key/value snapshots. Mutable values inside them (pointers,
// maps and slices) retain Go aliasing. Deleted entries remain only in iterators.
type Map struct {
	Key     *Shape
	Types   *TypeTable
	buckets map[uint64][]*MapEntry
	order   []*MapEntry
	count   int
}

// MapEntry holds one key and value. Live becomes false when the entry is deleted.
type MapEntry struct {
	Key, Value Value
	Live       bool
}

// NewMap creates a map with the supplied key shape and dynamic type table for interface
// comparisons.
func NewMap(key *Shape, ts *TypeTable) *Map {
	return &Map{Key: key, Types: ts, buckets: make(map[uint64][]*MapEntry)}
}

// Len counts live entries. A nil map has length zero.
func (m *Map) Len() int {
	if m == nil {
		return 0
	}
	return m.count
}

// Find searches the caller-supplied hash bucket and compares keys using the map's key
// shape.
func (m *Map) Find(k Value, h uint64) (*MapEntry, bool, error) {
	return m.FindContext(context.Background(), k, h)
}

// FindContext searches the hash bucket and checks cancellation during comparisons.
func (m *Map) FindContext(ctx context.Context, k Value, h uint64) (*MapEntry, bool, error) {
	if m == nil {
		return nil, false, nil
	}
	for i, e := range m.buckets[h] {
		if i&255 == 255 {
			if err := ctx.Err(); err != nil {
				return nil, false, err
			}
		}
		eq, err := m.Key.EqualContext(ctx, e.Key, k, m.Types)
		if err != nil {
			return nil, false, err
		}
		if eq {
			return e, true, nil
		}
	}
	return nil, false, nil
}

// Put inserts a key/value pair or replaces the value for an equal key with the same hash.
func (m *Map) Put(k, v Value, h uint64) error {
	return m.PutContext(context.Background(), k, v, h)
}

// PutContext performs a cancellable lookup before inserting or replacing the entry.
func (m *Map) PutContext(ctx context.Context, k, v Value, h uint64) error {
	e, ok, err := m.FindContext(ctx, k, h)
	if err != nil {
		return err
	}
	if ok {
		e.Value = v
		return nil
	}
	e = &MapEntry{Key: k, Value: v, Live: true}
	m.buckets[h] = append(m.buckets[h], e)
	m.order = append(m.order, e)
	m.count++
	return nil
}

// Delete removes the matching key, if present, from the supplied hash bucket.
func (m *Map) Delete(k Value, h uint64) error {
	return m.DeleteContext(context.Background(), k, h)
}

// DeleteContext performs a cancellable lookup before removing a key.
func (m *Map) DeleteContext(ctx context.Context, k Value, h uint64) error {
	if m == nil {
		return nil
	}
	bucket := m.buckets[h]
	for i, e := range bucket {
		if i&255 == 255 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		eq, err := m.Key.EqualContext(ctx, e.Key, k, m.Types)
		if err != nil {
			return err
		}
		if eq {
			e.Live = false
			e.Key, e.Value = Value{}, Value{}
			m.count--
			copy(bucket[i:], bucket[i+1:])
			bucket[len(bucket)-1] = nil
			if len(bucket) == 1 {
				delete(m.buckets, h)
			} else {
				m.buckets[h] = bucket[:len(bucket)-1]
			}
			return nil
		}
	}
	return nil
}

// Clear removes all live entries.
func (m *Map) Clear() {
	if m == nil {
		return
	}
	for _, e := range m.order {
		e.Live = false
		e.Key, e.Value = Value{}, Value{}
	}
	clear(m.buckets)
	clear(m.order)
	m.order = nil
	m.count = 0
}

// Entries snapshots the existing iteration range; insertions may be skipped.
// Updates are observed and deleted entries are skipped by the iterator.
func (m *Map) Entries() []*MapEntry {
	if m == nil {
		return nil
	}
	return m.order[:len(m.order):len(m.order)]
}

// ProbeCount counts candidates in the supplied hash bucket.
func (m *Map) ProbeCount(hash uint64) uint64 {
	if m == nil {
		return 0
	}
	return uint64(len(m.buckets[hash]))
}

// EntryCount returns the size of the iteration range, including deleted slots.
func (m *Map) EntryCount() uint64 {
	if m == nil {
		return 0
	}
	return uint64(len(m.order))
}
