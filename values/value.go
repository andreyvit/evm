// Package values defines two-word values shared by KVO adapters and EVM.
// Concrete types and presence are supplied separately; interface values encode
// their dynamic type using a program-local TypeTable.
package values

import (
	"math"
	"unsafe"
)

// Value holds one VM cell. R carries bits and P is visible to the Go garbage collector.
// Use the declared type to choose an accessor.
type Value struct {
	R uint64
	P unsafe.Pointer
}

// Int packs a signed integer into the raw word.
func Int(v int64) Value { return Value{R: uint64(v)} }

// Uint packs an unsigned word.
func Uint(v uint64) Value { return Value{R: v} }

// Float32 packs an IEEE 754 binary32 value.
func Float32(v float32) Value { return Uint(uint64(math.Float32bits(v))) }

// AsFloat32 reads a value packed as binary32.
func (v Value) AsFloat32() float32 { return math.Float32frombits(uint32(v.R)) }

// Float packs an IEEE 754 binary64 value.
func Float(v float64) Value { return Value{R: math.Float64bits(v)} }

// Bool packs false as zero and true as one.
func Bool(v bool) Value {
	if v {
		return Value{R: 1}
	}
	return Value{}
}

// String retains the immutable string data without allocating a wrapper.
func String(v string) Value {
	return Value{R: uint64(len(v)), P: unsafe.Pointer(unsafe.StringData(v))}
}

// AsString requires StringType. The data must remain valid and immutable.
func (v Value) AsString() string { return unsafe.String((*byte)(v.P), v.R) }

// AsInt interprets the raw word as a signed integer.
func (v Value) AsInt() int64 { return int64(v.R) }

// AsFloat reads a value packed as binary64.
func (v Value) AsFloat() float64 { return math.Float64frombits(v.R) }

// Repr selects the register storage a type requires.
type Repr uint8

// Raw uses a word register, Pointer a pointer register, and Pair one of each.
const (
	Raw     Repr = 1
	Pointer Repr = 2
	Pair         = Raw | Pointer
)

// Type is external metadata. Identity is by pointer, not by name.
type Type struct {
	name string
	repr Repr
	own  OwnFunc
}

// NewType creates a distinct type identity with name and repr. Reuse the returned pointer
// across signatures.
func NewType(name string, repr Repr) *Type {
	if name == "" || repr < Raw || repr > Pair {
		panic("invalid value type")
	}
	return &Type{name: name, repr: repr}
}

// Name returns the diagnostic name of the type.
func (t *Type) Name() string { return t.name }

// Repr reports which registers hold a value of this type.
func (t *Type) Repr() Repr { return t.repr }

// Shared type identities for VM primitives and the any and error interfaces.
var (
	Int64      = NewType("i64", Raw)
	Uint64     = NewType("u64", Raw)
	Float64    = NewType("f64", Raw)
	Boolean    = NewType("bool", Raw)
	BoolType   = Boolean
	StringType = NewOwnedType("string", Pair, ownString)
	AnyType    = NewType("any", Pair)
	ErrorType  = NewType("error", Pair)
)

// Bytes borrows an immutable byte span for an API that consumes [Value.AsBytes].
// Keep the backing bytes valid and immutable while the span is in use.
// A guest []byte parameter requires a VM slice. To pass borrowed Go bytes
// to such a parameter, use [github.com/andreyvit/evm.VM.BorrowBytes].
func Bytes(b []byte) Value { return Value{R: uint64(len(b)), P: unsafe.Pointer(unsafe.SliceData(b))} }

// AsBytes returns a borrowed byte span. Keep its storage valid while using it.
func (v Value) AsBytes() []byte { return unsafe.Slice((*byte)(v.P), int(v.R)) }

// AsUint returns the unsigned raw word.
func (v Value) AsUint() uint64 { return v.R }

// AsBool reads a canonical boolean and panics for a word greater than one.
func (v Value) AsBool() bool {
	if v.R > 1 {
		panic("invalid boolean value")
	}
	return v.R != 0
}
