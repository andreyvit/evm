package values

import "reflect"

// Codec packs Go values into EVM values and unpacks them back to Go. Its functions do not inspect
// runtime types. Type is declaration metadata, used only when binding a codec.
// Strings and bytes borrow their input storage in both directions.
type Codec[T any] struct {
	Type   reflect.Type
	Unpack func(Value) T
	Pack   func(T) Value
}

// Signed accepts signed Go integer types and their named variants.
type Signed interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64
}

// Unsigned accepts unsigned Go integer types and their named variants.
type Unsigned interface {
	~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~uintptr
}

// SignedCodec packs and unpacks a Go signed integer of type T.
func SignedCodec[T Signed]() Codec[T] {
	return Codec[T]{reflect.TypeFor[T](), func(v Value) T { return T(v.AsInt()) }, func(v T) Value { return Int(int64(v)) }}
}

// UnsignedCodec packs and unpacks a Go unsigned integer of type T.
func UnsignedCodec[T Unsigned]() Codec[T] {
	return Codec[T]{reflect.TypeFor[T](), func(v Value) T { return T(v.AsUint()) }, func(v T) Value { return Uint(uint64(v)) }}
}

// BoolCodec packs and unpacks a Go boolean of type T.
func BoolCodec[T ~bool]() Codec[T] {
	return Codec[T]{reflect.TypeFor[T](), func(v Value) T { return T(v.AsBool()) }, func(v T) Value { return Bool(bool(v)) }}
}

// Float32Codec packs and unpacks a Go 32-bit float of type T.
func Float32Codec[T ~float32]() Codec[T] {
	return Codec[T]{reflect.TypeFor[T](), func(v Value) T { return T(v.AsFloat32()) }, func(v T) Value { return Float32(float32(v)) }}
}

// Float64Codec packs and unpacks a Go 64-bit float of type T.
func Float64Codec[T ~float64]() Codec[T] {
	return Codec[T]{reflect.TypeFor[T](), func(v Value) T { return T(v.AsFloat()) }, func(v T) Value { return Float(float64(v)) }}
}

// StringCodec packs and unpacks a Go string of type T. The storage is borrowed.
func StringCodec[T ~string]() Codec[T] {
	return Codec[T]{reflect.TypeFor[T](), func(v Value) T { return T(v.AsString()) }, func(v T) Value { return String(string(v)) }}
}

// BytesCodec packs and unpacks a Go byte slice of type T. The storage is borrowed.
func BytesCodec[T ~[]byte]() Codec[T] {
	return Codec[T]{reflect.TypeFor[T](), func(v Value) T { return T(v.AsBytes()) }, func(v T) Value { return Bytes([]byte(v)) }}
}
