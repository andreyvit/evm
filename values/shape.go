package values

import (
	"context"
	"errors"
	"hash/maphash"
	"math"
	"reflect"
	"unsafe"
)

// Shape describes typed VM storage. Descriptors, including recursive graphs,
// are built before use and never mutated by execution. Link snapshots them.
// Scalar cells hold one Value. Structs/arrays flatten their members into cells;
// their register values point to immutable snapshots (nil means all zero).
type Shape struct {
	CellStruct       *CellStruct
	Native           *NativeLayout // optional live Go representation, distinct from Cells
	NativeAllocation *NativeLayout // backing for newly allocated collections; does not change stored values
	// NativePointerType marks a typed-pair physical representation of a live Go
	// pointer. Representations of the same logical type and Go pointer type
	// compare by address, independently of their field-access plans.
	NativePointerType reflect.Type
	// DisplayName is optional source-language spelling, prepared at compile time.
	DisplayName string
	Methods     []Method

	Params, Results []*Shape
	// PointerLike gives opaque typed pairs pointer nil semantics: P == nil is
	// the zero value regardless of representation metadata. Other pairs may
	// legitimately carry nonzero auxiliary data with a nil pointer.
	PointerLike bool
	Variadic    bool
	Type        *Type
	Kind        Kind
	Bits        uint8
	Elem, Key   *Shape
	Fields      []Field
	Len         uint64
	Cells       uint64
}

// Method is a receiver-free interface requirement. ID includes the defining
// package path for unexported methods.
type Method struct {
	ID        string
	Signature *Shape
}

// Field describes one struct field and its location in VM storage.
type Field struct {
	Embedded bool
	Tag      string
	Name     string
	Shape    *Shape
	Offset   uint64
}

// Kind identifies a shape's Go value category.
type Kind uint8

// Shape kinds select the storage and operations for a guest Go type.
const (
	BoolKind Kind = iota + 1
	IntKind
	UintKind
	FloatKind
	StringKind
	PointerKind
	StructKind
	ArrayKind
	SliceKind
	MapKind
	ComplexKind
	FunctionKind
	InterfaceKind
	// TypedPairKind carries a registered physical layout and auxiliary word.
	TypedPairKind
	TimestampKind
	// NativeValueKind retains an opaque Go interface with native equality.
	NativeValueKind
)

// Aggregate reports whether the value occupies addressable storage for a struct, array, or
// complex128.
func (s *Shape) Aggregate() bool {
	return s.Kind == StructKind || s.Kind == ArrayKind || s.Kind == ComplexKind && s.Bits == 128
}

// Stored reads the value at p using this shape. Aggregate values refer to their storage.
func (s *Shape) Stored(p unsafe.Pointer) Value {
	if s.Aggregate() {
		return Value{P: p}
	}
	if p == nil {
		return Value{}
	}
	return *(*Value)(p)
}

// Store writes v into storage laid out according to this shape.
func (s *Shape) Store(p unsafe.Pointer, v Value) {
	if s.Aggregate() {
		dst := CellSlice(p, s.Cells)
		if v.P == nil {
			clear(dst)
		} else {
			copy(dst, CellSlice(v.P, s.Cells))
		}
	} else {
		if s.Type.Repr() == Raw {
			v.P = nil
		}
		if s.Type.Repr() == Pointer {
			v.R = 0
		}
		*(*Value)(p) = v
	}
}

// CellAt returns the address of cell n relative to p. A nil base yields nil.
func CellAt(p unsafe.Pointer, n uint64) unsafe.Pointer {
	if p == nil {
		return nil
	}
	return unsafe.Add(p, uintptr(n)*unsafe.Sizeof(Value{}))
}

// CellSlice views n consecutive VM cells at p without copying.
func CellSlice(p unsafe.Pointer, n uint64) []Value {
	if n == 0 {
		return nil
	}
	return unsafe.Slice((*Value)(p), int(n))
}

// Comparable reports whether values of this shape support Go equality.
func (s *Shape) Comparable() bool {
	if s.CellStruct != nil {
		for _, f := range s.Fields {
			if !f.Shape.Comparable() {
				return false
			}
		}
		return true
	}
	switch s.Kind {
	case SliceKind, MapKind, FunctionKind:
		return false
	case StructKind:
		if native := s.nativeComparison(); native != nil && !native.Comparable {
			return false
		}
		for i := range s.Fields {
			f := &s.Fields[i]
			if !f.Shape.Comparable() {
				return false
			}
		}
	case ArrayKind:
		return s.Elem.Comparable()
	}
	return true
}

// Equal compares two values using the shape and dynamic type table.
func (s *Shape) Equal(a, b Value, ts *TypeTable) (bool, error) {
	return s.EqualContext(context.Background(), a, b, ts)
}

// EqualContext allows cancellation during traversal of compound values.
func (s *Shape) EqualContext(ctx context.Context, a, b Value, ts *TypeTable) (bool, error) {
	return s.equal(ctx, a, b, ts, 0)
}

// maxComparisonDepth bounds interface values nested inside one another.
// Each level recurses on the Go stack, and a stack overflow is fatal.
const maxComparisonDepth = 10_000

func (s *Shape) equal(ctx context.Context, a, b Value, ts *TypeTable, depth int) (bool, error) {
	if s.CellStruct != nil {
		for i, f := range s.Fields {
			equal, err := f.Shape.equal(ctx, s.CellStruct.Get(a, i), s.CellStruct.Get(b, i), ts, depth)
			if err != nil || !equal {
				return equal, err
			}
		}
		return true, nil
	}
	switch s.Kind {
	case InterfaceKind:
		if err := ctx.Err(); err != nil {
			return false, err
		}
		aID, bID := ts.Index(a), ts.Index(b)
		if aID != bID {
			return false, nil
		}
		if aID == 0 {
			return true, nil
		}
		shape, x, err := ts.Unpack(a)
		if err != nil {
			return false, err
		}
		_, y, err := ts.Unpack(b)
		if err != nil {
			return false, err
		}
		if !ts.Comparable(aID) {
			return false, &ComparisonError{Type: shape.Type.Name()}
		}
		if depth >= maxComparisonDepth {
			return false, &ComparisonError{Type: shape.Type.Name(), cause: ErrComparisonDepth}
		}
		return shape.equal(ctx, x, y, ts, depth+1)
	case NativeValueKind:
		return nativeEqual(a, b)
	case TimestampKind:
		return a.AsTime() == b.AsTime(), nil
	case StringKind:
		return a.AsString() == b.AsString(), nil
	case FloatKind:
		return floatEqual(s.Bits, a, b), nil
	case PointerKind:
		return a.P == b.P, nil
	case TypedPairKind:
		if s.PointerLike && a.P == nil && b.P == nil {
			return true, nil
		}
		if a == b {
			return true, nil
		}
		ar, br := a.Representation().Shape(), b.Representation().Shape()
		return s.PointerLike && ar != nil && br != nil && ar.Type == br.Type && ar.NativePointerType != nil && ar.NativePointerType == br.NativePointerType && a.P == b.P, nil
	case StructKind:
		if s.nativeComparison() != nil {
			return s.equalNative(ctx, a, b, ts, depth)
		}

		for i := range s.Fields {
			if i&255 == 255 {
				if err := ctx.Err(); err != nil {
					return false, err
				}
			}
			f := &s.Fields[i]
			if f.Name != "_" {
				eq, err := f.Shape.equal(ctx, f.Shape.Stored(CellAt(a.P, f.Offset)), f.Shape.Stored(CellAt(b.P, f.Offset)), ts, depth)
				if err != nil || !eq {
					return eq, err
				}
			}
		}
		return true, nil
	case ArrayKind:
		if s.Elem.Cells == 0 {
			return true, nil
		}
		for i := uint64(0); i < s.Len; i++ {
			if i&255 == 255 {
				if err := ctx.Err(); err != nil {
					return false, err
				}
			}
			eq, err := s.Elem.equal(ctx, s.Elem.Stored(CellAt(a.P, i*s.Elem.Cells)), s.Elem.Stored(CellAt(b.P, i*s.Elem.Cells)), ts, depth)
			if err != nil || !eq {
				return eq, err
			}
		}
		return true, nil
	case ComplexKind:
		if s.Bits == 64 {
			return math.Float32frombits(uint32(a.R)) == math.Float32frombits(uint32(b.R)) && math.Float32frombits(uint32(a.R>>32)) == math.Float32frombits(uint32(b.R>>32)), nil
		}
		x := floatEqual(s.Elem.Bits, s.Elem.Stored(a.P), s.Elem.Stored(b.P))
		y := floatEqual(s.Elem.Bits, s.Elem.Stored(CellAt(a.P, 1)), s.Elem.Stored(CellAt(b.P, 1)))
		return x && y, nil
	case SliceKind, MapKind, FunctionKind:
		return false, &ComparisonError{Type: s.Type.Name()}
	default:
		return a.R == b.R, nil
	}
}
func hashMix(h, x uint64) uint64 { return (h ^ x) * 1099511628211 }

// Hash hashes a value using the same equality rules as [Shape.Equal].
func (s *Shape) Hash(v Value, ts *TypeTable) (uint64, error) {
	return s.HashContext(context.Background(), v, ts)
}

// HashContext allows cancellation during traversal of compound values.
func (s *Shape) HashContext(ctx context.Context, v Value, ts *TypeTable) (uint64, error) {
	return s.hash(ctx, v, ts, 0)
}

func (s *Shape) hash(ctx context.Context, v Value, ts *TypeTable, depth int) (uint64, error) {
	if s.CellStruct != nil {
		var h uint64
		for i, f := range s.Fields {
			n, err := f.Shape.hash(ctx, s.CellStruct.Get(v, i), ts, depth)
			if err != nil {
				return 0, err
			}
			h = hashMix(h, n)
		}
		return h, nil
	}

	h := uint64(14695981039346656037)
	switch s.Kind {
	case InterfaceKind:
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		id := ts.Index(v)
		if id == 0 {
			return 0, nil
		}
		shape, x, err := ts.Unpack(v)
		if err != nil {
			return 0, err
		}
		if !ts.Comparable(id) {
			return 0, &ComparisonError{Type: shape.Type.Name(), Hash: true}
		}
		if depth >= maxComparisonDepth {
			return 0, &ComparisonError{Type: shape.Type.Name(), Hash: true, cause: ErrComparisonDepth}
		}
		n, err := shape.hash(ctx, x, ts, depth+1)
		return hashMix(id, n), err
	case StringKind:
		text := v.AsString()
		for len(text) > 0 {
			n := min(len(text), 4096)
			for _, b := range []byte(text[:n]) {
				h = hashMix(h, uint64(b))
			}
			text = text[n:]
			if len(text) > 0 {
				if err := ctx.Err(); err != nil {
					return 0, err
				}
			}
		}
		return h, nil
	case NativeValueKind:
		return nativeHash(v)
	case TimestampKind:
		return maphash.Comparable(nativeHashSeed, v.AsTime()), nil
	case FloatKind:
		return floatHash(s.Bits, v), nil
	case PointerKind:
		return uint64(uintptr(v.P)), nil
	case TypedPairKind:
		if s.PointerLike && v.P == nil {
			return 0, nil
		}
		if r := v.Representation().Shape(); s.PointerLike && r != nil && r.NativePointerType != nil {
			return uint64(uintptr(v.P)), nil
		}
		return hashMix(v.R, uint64(uintptr(v.P))), nil
	case StructKind:
		if s.nativeComparison() != nil {
			return s.hashNative(ctx, v, ts, depth)
		}

		for i := range s.Fields {
			if i&255 == 255 {
				if err := ctx.Err(); err != nil {
					return 0, err
				}
			}
			f := &s.Fields[i]
			if f.Name != "_" {
				n, err := f.Shape.hash(ctx, f.Shape.Stored(CellAt(v.P, f.Offset)), ts, depth)
				if err != nil {
					return 0, err
				}
				h = hashMix(h, n)
			}
		}
		return h, nil
	case ArrayKind:
		if s.Elem.Cells == 0 {
			return h, nil
		}
		for i := uint64(0); i < s.Len; i++ {
			if i&255 == 255 {
				if err := ctx.Err(); err != nil {
					return 0, err
				}
			}
			n, err := s.Elem.hash(ctx, s.Elem.Stored(CellAt(v.P, i*s.Elem.Cells)), ts, depth)
			if err != nil {
				return 0, err
			}
			h = hashMix(h, n)
		}
		return h, nil
	case ComplexKind:
		var a, b uint64
		if s.Bits == 64 {
			a = floatHash(s.Elem.Bits, Value{R: uint64(uint32(v.R))})
			b = floatHash(s.Elem.Bits, Value{R: v.R >> 32})
		} else {
			a = floatHash(s.Elem.Bits, s.Elem.Stored(v.P))
			b = floatHash(s.Elem.Bits, s.Elem.Stored(CellAt(v.P, 1)))
		}
		return hashMix(a, b), nil
	case SliceKind, MapKind, FunctionKind:
		return 0, &ComparisonError{Type: s.Type.Name(), Hash: true}
	default:
		return v.R, nil
	}
}

// SliceValue packs a slice's data pointer, length, and capacity into a VM cell.
func SliceValue(p unsafe.Pointer, length, capacity uint32) Value {
	return Value{R: uint64(length) | uint64(capacity)<<32, P: p}
}

// SliceLen extracts the low 32 bits of the packed slice header as its length.
func (v Value) SliceLen() uint32 {
	if v.IsBorrowedByteView() {
		return v.byteView().length
	}
	if v.R == 1 && v.P != nil {
		view := (*NativeSliceView)(v.P)
		return view.Length
	}
	return uint32(v.R)
}

// SliceCap extracts the capacity from the high 32 bits of the packed slice header.
func (v Value) SliceCap() uint32 {
	if v.IsBorrowedByteView() {
		return v.byteView().capacity
	}
	if v.R == 1 && v.P != nil {
		view := (*NativeSliceView)(v.P)
		return view.Capacity
	}
	return uint32(v.R >> 32)
}

// Work bounds traversal of a value before hashing/comparison. It follows value
// fields only, never pointers; repeated string fields count each traversal.
func (s *Shape) Work(v Value, limit uint64, ts *TypeTable) (uint64, bool) {
	n := uint64(1)
	if limit == 0 {
		return 0, false
	}
	if s.Kind == StringKind {
		return max(1, v.R), v.R <= limit
	}
	add := func(child *Shape, v Value) bool {
		c, ok := child.Work(v, limit-n, ts)
		if !ok {
			return false
		}
		n += c
		return true
	}
	if s.CellStruct != nil {
		for i, f := range s.Fields {
			if !add(f.Shape, s.CellStruct.Get(v, i)) {
				return 0, false
			}
		}
		return n, true
	}
	switch s.Kind {
	case InterfaceKind:
		if v != (Value{}) {
			child, x, err := ts.Unpack(v)
			if err != nil {
				return 0, false
			}
			if !add(child, x) {
				return 0, false
			}
		}
	case StructKind:
		if s.nativeComparison() != nil {
			return s.workNative(v, limit, ts)
		}

		for i := range s.Fields {
			f := &s.Fields[i]
			if f.Name != "_" && !add(f.Shape, f.Shape.Stored(CellAt(v.P, f.Offset))) {
				return 0, false
			}
		}
	case ArrayKind:
		if s.Elem.Cells == 0 {
			return n, true
		}
		if s.Len > limit-n {
			return 0, false
		}
		for i := uint64(0); i < s.Len; i++ {
			if !add(s.Elem, s.Elem.Stored(CellAt(v.P, i*s.Elem.Cells))) {
				return 0, false
			}
		}
	}
	return n, true
}

func floatEqual(bits uint8, a, b Value) bool {
	if bits == 32 {
		return math.Float32frombits(uint32(a.R)) == math.Float32frombits(uint32(b.R))
	}
	return a.AsFloat() == b.AsFloat()
}
func floatHash(bits uint8, v Value) uint64 {
	if bits == 32 {
		if math.Float32frombits(uint32(v.R)) == 0 {
			return 0
		}
	} else if v.AsFloat() == 0 {
		return 0
	}
	return v.R
}

// ComparisonError is a Go language panic condition, distinct from corrupt
// interface storage. EVM may recover it; invalid type indexes stay fatal.
// ErrComparisonDepth reports a value nested too deeply to compare or hash.
var ErrComparisonDepth = errors.New("value is nested too deeply to compare")

// ComparisonError reports a failure while comparing guest values.
type ComparisonError struct {
	cause error
	Type  string
	Hash  bool
}

// Unwrap returns the underlying error.
func (e *ComparisonError) Unwrap() error { return e.cause }

// Error describes the comparison failure.
func (e *ComparisonError) Error() string {
	if e.cause != nil {
		return e.cause.Error()
	}
	if e.Hash {
		return "hash of unhashable type " + e.Type
	}
	return "comparing uncomparable type " + e.Type
}
