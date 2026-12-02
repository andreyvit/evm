package fast1

import (
	"fmt"
	"github.com/andreyvit/evm/kvo"
	"iter"
	"math"
	"slices"
	"unsafe"
)

// ImmutableRecord is a high-level interface to immutableRecordData, representing
// an immutable a tree of objects in a binary format suitable for storing
// on disk and optimized for random access.
type ImmutableRecord struct {
	rootType kvo.AnyType
	data     ImmutableRecordData
}

// EmptyRecord returns an empty immutable record with the specified root type.
func EmptyRecord(rootType kvo.AnyType) ImmutableRecord {
	return ImmutableRecord{rootType, emptyImmutableRecordData}
}

// LoadRecord views packed bytes as a record with the supplied logical root type.
func LoadRecord(data []byte, rootType kvo.AnyType) ImmutableRecord {
	return ImmutableRecord{rootType, LoadRecordData(data)}
}

// LoadRecordData views the bytes as packed words without copying. Their length must be a
// multiple of eight.
func LoadRecordData(data []byte) ImmutableRecordData {
	if len(data) == 0 {
		return emptyImmutableRecordData
	} else {
		if len(data)&0x7 != 0 {
			panic(fmt.Sprintf("record data must be 8-byte aligned (len = %d)", len(data)))
		}
		return ImmutableRecordData(unsafe.Slice((*uint64)(unsafe.Pointer(&data[0])), len(data)/8))
	}
}

// Record interprets the packed words using the supplied root type.
func (data ImmutableRecordData) Record(rootType kvo.AnyType) ImmutableRecord {
	if len(data) == 0 {
		data = emptyImmutableRecordData
	}
	return ImmutableRecord{rootType, data}
}

// Data returns the underlying packed record words.
func (r ImmutableRecord) Data() ImmutableRecordData {
	return r.data
}

// Pack returns the underlying packed record words without re-encoding.
func (r ImmutableRecord) Pack() ImmutableRecordData {
	return r.data
}

// Root returns the root object's read-only map.
func (r ImmutableRecord) Root() ImmutableMap {
	return ImmutableMap{r.rootType, r.data, r.data.RootObject()}
}

// AnyRoot returns the root through the common map interface.
func (r ImmutableRecord) AnyRoot() AnyFast1Map {
	return r.Root()
}

// ImmutableMap is a read-only view of one object in a packed Fast1 record.
type ImmutableMap struct {
	typ kvo.AnyType
	rec ImmutableRecordData
	obj ImmutableObjectData // non-nil (even if empty) unless object missing
}

// IsMissing reports whether this map has no object.
func (m ImmutableMap) IsMissing() bool { return m.obj == nil }

// RecordWithThisRoot returns a record over the same packed data using this map's logical
// type.
func (m ImmutableMap) RecordWithThisRoot() ImmutableRecord { return m.rec.Record(m.typ) }

// RecordData returns the complete record that contains the map.
func (m ImmutableMap) RecordData() ImmutableRecordData { return m.rec }

// Packable returns the enclosing packed record.
func (m ImmutableMap) Packable() Packable { return m.rec }

// Type returns the map's logical type.
func (m ImmutableMap) Type() kvo.AnyType { return m.typ }

// Dump formats the map for inspection.
func (m ImmutableMap) Dump() string { return Dump(m) }

// Get reads the word for key, returning zero if absent.
func (m ImmutableMap) Get(key uint64) uint64 { return m.obj.MapGet(key) }

// KeyCount returns the number of keys in this object.
func (m ImmutableMap) KeyCount() int { return m.obj.KeyCount() }

// Keys returns the map's key words. Treat the underlying storage as immutable.
func (m ImmutableMap) Keys() []uint64 { return m.obj.MapKeys() }

// KeySeq iterates the keys without copying them.
func (m ImmutableMap) KeySeq() iter.Seq[uint64] {
	return func(yield func(uint64) bool) {
		for _, k := range m.Keys() {
			if !yield(k) {
				break
			}
		}
	}
}

// KeyModel resolves the logical value type for key.
func (m ImmutableMap) KeyModel(key uint64) kvo.AnyType {
	if m.typ == nil {
		return nil
	} else {
		return m.typ.MapValueType(key)
	}
}

// GetMap opens the child map at key.
func (m ImmutableMap) GetMap(key uint64) ImmutableMap {
	valueType := m.KeyModel(key)
	raw := m.Get(key)
	if raw == 0 {
		return ImmutableMap{valueType, m.rec, nil}
	} else {
		return ImmutableMap{valueType, m.rec, m.rec.Object(objectIndex(raw))}
	}
}

// GetChildWord reads a word from a known child map without constructing a typed view.
// The boolean reports presence of the child. A missing word reads as zero.
func (m ImmutableMap) GetChildWord(child, key uint64) (uint64, bool) {
	ref := m.Get(child)
	if ref == 0 {
		return 0, false
	}
	return m.rec.Object(objectIndex(ref)).MapGet(key), true
}

// GetAnyMap opens a child through the common read interface.
func (m ImmutableMap) GetAnyMap(key uint64) AnyFast1Map {
	return m.GetMap(key)
}

// Items iterates the object's key/value word pairs.
func (m ImmutableMap) Items() func(yield func(k, v uint64) bool) {
	return m.items
}
func (m ImmutableMap) items(yield func(k, v uint64) bool) {
	n := len(m.obj) / 2
	for i := 0; i < n; i++ {
		if !yield(m.obj[i], m.obj[i+n]) {
			break
		}
	}
}

// TODO
type List struct {
	itemModel *kvo.Model
	rec       ImmutableRecord
	obj       ImmutableObjectData
}

// ImmutableRecordData provides for random access to an immutable tree of
// objects stored in a binary format suitable for mmap'ing.
//
// The format is as follows:
//
//	 record -> flags:32 count:32 (objectKind:4 offset:28 size:32)... object...
//
//	 object -> map | arrayOrSet | stringOrBlob
//
//		map -> key1 ... keyN valueOrRef1 ... valueOrRefN  (N determined by map size; keys are sorted)
//		arrayOrSet -> valueOrRef1 ... valueOrRefN  (N is determined by array/set size; set elements are sorted)
//		stringOrBlob is just raw bytes  (this is why object directory stores sizes in bytes)
//
//	 valueOrRef -> uint:64 | subobject:64
//
//		subobject -> inlineStringOrData:64 | objectRef:64
//		  inlineStringOrData -> alwaysOne:1 zeros:4 byteCount:3 inlineBytes:[7]byte
//		  objectRef -> alwaysZero:1 zeroes:31 objectIndex:32
//
// Note that only maps are implements so far.
type ImmutableRecordData []uint64

var emptyImmutableRecordData = ImmutableRecordData{0}

// EmptyImmutableRecordData returns the packed representation of an empty record.
func EmptyImmutableRecordData() ImmutableRecordData {
	return emptyImmutableRecordData
}

// Pack returns the underlying packed record words without re-encoding.
func (r ImmutableRecordData) Pack() ImmutableRecordData {
	return r
}

// HexString formats the packed words for inspection.
func (r ImmutableRecordData) HexString() string {
	return HexString(r)
}

// Bytes views the packed words as bytes without copying.
func (r ImmutableRecordData) Bytes() []byte {
	if len(r) == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(&r[0])), len(r)*8)
}

// Uints returns the underlying word slice. Treat it as read-only.
func (r ImmutableRecordData) Uints() []uint64 {
	return []uint64(r)
}

func (r ImmutableRecordData) bytes(i, n int) []byte {
	if i < 0 || i >= len(r) || n < 0 || n/8+(n%8+7)/8 > len(r)-i {
		panic("out of bounds")
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(&r[i])), n)
}
func (r ImmutableRecordData) word(off int) uint64 {
	return r[off]
}

// ObjectCount reads the object count from the packed header.
func (r ImmutableRecordData) ObjectCount() int {
	return objectIndex(r.word(0) & 0xFFFF_FFFF)
}
func (r ImmutableRecordData) objectOffsetSize(i int) uint64 {
	if n := r.ObjectCount(); i < 0 || i >= n {
		panic(fmt.Sprintf("object index out of bounds (i = %d, len = %d)", i, n))
	}
	return r.objectOffsetSizeUnchecked(i)
}
func (r ImmutableRecordData) objectOffsetSizeUnchecked(i int) uint64 {
	return r.word(1 + i)
}
func objectIndex(ref uint64) int {
	if ref > min(math.MaxInt, math.MaxUint32) {
		panic("object index out of bounds")
	}
	return int(ref)
}

func objectWordCount(size uint32) int {
	return int(size/8) + int((size%8+7)/8)
}

// Object returns the object at index i. An out-of-range index panics.
func (r ImmutableRecordData) Object(i int) ImmutableObjectData {
	o, _, _ := r.object(i)
	return o
}

// RootObject returns object zero, or nil when the record contains no objects.
func (r ImmutableRecordData) RootObject() ImmutableObjectData {
	if r.ObjectCount() == 0 {
		return nil
	}
	return r.Object(0)
}
func (r ImmutableRecordData) object(i int) (ImmutableObjectData, objectKind, uint32) {
	kind, off, size := unpackKindOffsetSize(r.objectOffsetSize(i))
	start := int(off)
	end := start + objectWordCount(size)
	return ImmutableObjectData(r[start:end]), kind, size
}

// ImmutableObjectData represents a single object within ImmutableRecordData.
// It can be a map, an array or a set. Could even be a string or a blob, but
// we'd lack the exact size info, and those are better represented as []byte.
type ImmutableObjectData []uint64

// KeyCount returns the number of keys in this object.
func (m ImmutableObjectData) KeyCount() int {
	return len(m) / 2
}

// MapKeys returns the key portion of the packed object's words.
func (m ImmutableObjectData) MapKeys() []uint64 {
	return m[:len(m)/2]
}

// MapGet looks up the stored word for key, returning zero if absent.
func (m ImmutableObjectData) MapGet(key uint64) uint64 {
	n := len(m) / 2
	if n <= 8 {
		for i, k := range m[:n] {
			if k == key {
				return m[n+i]
			}
		}
		return 0
	}
	if i, found := slices.BinarySearch(m[:n], key); found {
		return m[i+n]
	}
	return 0
}
