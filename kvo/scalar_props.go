package kvo

import (
	"github.com/andreyvit/evm/values"
)

// Scalar property references contain only the permanent code. Their concrete
// type selects conversion, so Get does not consult a codec or use reflection.
// The phantom marker prevents conversions between differently typed codes.

// SignedPropRef identifies a signed integer property by its stable schema code.
type SignedPropRef[T values.Signed] struct {
	_    [0]*T
	code uint64
}

// Code returns the stable property code.
func (p SignedPropRef[T]) Code() uint64 { return p.code }

// Get reads the typed value directly from the record.
func (p SignedPropRef[T]) Get(r Record) T { v := r.GetValue(p.code); return T(v.AsInt()) }
func (p SignedPropRef[T]) readEditor(e *Editor) T {
	v := e.GetValue(p.code)
	return T(v.AsInt())
}
func (p SignedPropRef[T]) toValue(v T) values.Value { return values.Int(int64(v)) }

// Set writes the typed value through the editor.
func (p SignedPropRef[T]) Set(e *Editor, v T) { e.SetValue(p.code, p.toValue(v)) }

// BindSignedProp binds an existing property and checks its compatibility with the signed
// integer codec.
func BindSignedProp[T values.Signed](schema *Schema, code uint64) SignedPropRef[T] {
	checkCodec(schema.MustPropByCode(code).AnyType(), values.SignedCodec[T]())
	return SignedPropRef[T]{code: code}
}

// NewSignedProp registers a signed integer property and returns its typed accessor.
func NewSignedProp[T values.Signed](schema *Schema, code uint64, name string, typ AnyType) SignedPropRef[T] {
	checkCodec(typ, values.SignedCodec[T]())
	NewProp(schema, code, name, typ, nil)
	return SignedPropRef[T]{code: code}
}

// UnsignedPropRef identifies a unsigned integer property by its stable schema code.
type UnsignedPropRef[T values.Unsigned] struct {
	_    [0]*T
	code uint64
}

// Code returns the stable property code.
func (p UnsignedPropRef[T]) Code() uint64 { return p.code }

// Get reads the typed value directly from the record.
func (p UnsignedPropRef[T]) Get(r Record) T { v := r.GetValue(p.code); return T(v.AsUint()) }
func (p UnsignedPropRef[T]) readEditor(e *Editor) T {
	v := e.GetValue(p.code)
	return T(v.AsUint())
}
func (p UnsignedPropRef[T]) toValue(v T) values.Value { return values.Uint(uint64(v)) }

// Set writes the typed value through the editor.
func (p UnsignedPropRef[T]) Set(e *Editor, v T) { e.SetValue(p.code, p.toValue(v)) }

// BindUnsignedProp binds an existing property and checks its compatibility with the
// unsigned integer codec.
func BindUnsignedProp[T values.Unsigned](schema *Schema, code uint64) UnsignedPropRef[T] {
	checkCodec(schema.MustPropByCode(code).AnyType(), values.UnsignedCodec[T]())
	return UnsignedPropRef[T]{code: code}
}

// NewUnsignedProp registers a unsigned integer property and returns its typed accessor.
func NewUnsignedProp[T values.Unsigned](schema *Schema, code uint64, name string, typ AnyType) UnsignedPropRef[T] {
	checkCodec(typ, values.UnsignedCodec[T]())
	NewProp(schema, code, name, typ, nil)
	return UnsignedPropRef[T]{code: code}
}

// StringPropRef identifies a string property by its stable schema code.
type StringPropRef[T ~string] struct {
	_    [0]*T
	code uint64
}

// Code returns the stable property code.
func (p StringPropRef[T]) Code() uint64 { return p.code }

// Get reads the typed value directly from the record.
func (p StringPropRef[T]) Get(r Record) T { v := r.GetValue(p.code); return T(v.AsString()) }
func (p StringPropRef[T]) readEditor(e *Editor) T {
	v := e.GetValue(p.code)
	return T(v.AsString())
}
func (p StringPropRef[T]) toValue(v T) values.Value { return values.String(string(v)) }

// Set writes the typed value through the editor.
func (p StringPropRef[T]) Set(e *Editor, v T) { e.SetValue(p.code, p.toValue(v)) }

// BindStringProp binds an existing property and checks its compatibility with the string
// codec.
func BindStringProp[T ~string](schema *Schema, code uint64) StringPropRef[T] {
	checkCodec(schema.MustPropByCode(code).AnyType(), values.StringCodec[T]())
	return StringPropRef[T]{code: code}
}

// NewStringProp registers a string property and returns its typed accessor.
func NewStringProp[T ~string](schema *Schema, code uint64, name string, typ AnyType) StringPropRef[T] {
	checkCodec(typ, values.StringCodec[T]())
	NewProp(schema, code, name, typ, nil)
	return StringPropRef[T]{code: code}
}

// BoolPropRef identifies a boolean property by its stable schema code.
type BoolPropRef[T ~bool] struct {
	_    [0]*T
	code uint64
}

// Code returns the stable property code.
func (p BoolPropRef[T]) Code() uint64 { return p.code }

// Get reads the typed value directly from the record.
func (p BoolPropRef[T]) Get(r Record) T { v := r.GetValue(p.code); return T(v.AsBool()) }
func (p BoolPropRef[T]) readEditor(e *Editor) T {
	v := e.GetValue(p.code)
	return T(v.AsBool())
}
func (p BoolPropRef[T]) toValue(v T) values.Value { return values.Bool(bool(v)) }

// Set writes the typed value through the editor.
func (p BoolPropRef[T]) Set(e *Editor, v T) { e.SetValue(p.code, p.toValue(v)) }

// BindBoolProp binds an existing property and checks its compatibility with the boolean
// codec.
func BindBoolProp[T ~bool](schema *Schema, code uint64) BoolPropRef[T] {
	checkCodec(schema.MustPropByCode(code).AnyType(), values.BoolCodec[T]())
	return BoolPropRef[T]{code: code}
}

// NewBoolProp registers a boolean property and returns its typed accessor.
func NewBoolProp[T ~bool](schema *Schema, code uint64, name string, typ AnyType) BoolPropRef[T] {
	checkCodec(typ, values.BoolCodec[T]())
	NewProp(schema, code, name, typ, nil)
	return BoolPropRef[T]{code: code}
}

// Float32PropRef identifies a 32-bit floating-point property by its stable schema code.
type Float32PropRef[T ~float32] struct {
	_    [0]*T
	code uint64
}

// Code returns the stable property code.
func (p Float32PropRef[T]) Code() uint64 { return p.code }

// Get reads the typed value directly from the record.
func (p Float32PropRef[T]) Get(r Record) T { v := r.GetValue(p.code); return T(v.AsFloat32()) }
func (p Float32PropRef[T]) readEditor(e *Editor) T {
	v := e.GetValue(p.code)
	return T(v.AsFloat32())
}
func (p Float32PropRef[T]) toValue(v T) values.Value { return values.Float32(float32(v)) }

// Set writes the typed value through the editor.
func (p Float32PropRef[T]) Set(e *Editor, v T) { e.SetValue(p.code, p.toValue(v)) }

// BindFloat32Prop binds an existing property and checks its compatibility with the 32-bit
// floating-point codec.
func BindFloat32Prop[T ~float32](schema *Schema, code uint64) Float32PropRef[T] {
	checkCodec(schema.MustPropByCode(code).AnyType(), values.Float32Codec[T]())
	return Float32PropRef[T]{code: code}
}

// NewFloat32Prop registers a 32-bit floating-point property and returns its typed
// accessor.
func NewFloat32Prop[T ~float32](schema *Schema, code uint64, name string, typ AnyType) Float32PropRef[T] {
	checkCodec(typ, values.Float32Codec[T]())
	NewProp(schema, code, name, typ, nil)
	return Float32PropRef[T]{code: code}
}

// Float64PropRef identifies a 64-bit floating-point property by its stable schema code.
type Float64PropRef[T ~float64] struct {
	_    [0]*T
	code uint64
}

// Code returns the stable property code.
func (p Float64PropRef[T]) Code() uint64 { return p.code }

// Get reads the typed value directly from the record.
func (p Float64PropRef[T]) Get(r Record) T { v := r.GetValue(p.code); return T(v.AsFloat()) }
func (p Float64PropRef[T]) readEditor(e *Editor) T {
	v := e.GetValue(p.code)
	return T(v.AsFloat())
}
func (p Float64PropRef[T]) toValue(v T) values.Value { return values.Float(float64(v)) }

// Set writes the typed value through the editor.
func (p Float64PropRef[T]) Set(e *Editor, v T) { e.SetValue(p.code, p.toValue(v)) }

// BindFloat64Prop binds an existing property and checks its compatibility with the 64-bit
// floating-point codec.
func BindFloat64Prop[T ~float64](schema *Schema, code uint64) Float64PropRef[T] {
	checkCodec(schema.MustPropByCode(code).AnyType(), values.Float64Codec[T]())
	return Float64PropRef[T]{code: code}
}

// NewFloat64Prop registers a 64-bit floating-point property and returns its typed
// accessor.
func NewFloat64Prop[T ~float64](schema *Schema, code uint64, name string, typ AnyType) Float64PropRef[T] {
	checkCodec(typ, values.Float64Codec[T]())
	NewProp(schema, code, name, typ, nil)
	return Float64PropRef[T]{code: code}
}

// BytesPropRef identifies a byte-slice property by its stable schema code.
type BytesPropRef[T ~[]byte] struct {
	_    [0]*T
	code uint64
}

// Code returns the stable property code.
func (p BytesPropRef[T]) Code() uint64 { return p.code }

// Get reads the typed value directly from the record.
func (p BytesPropRef[T]) Get(r Record) T { v := r.GetValue(p.code); return T(v.AsBytes()) }
func (p BytesPropRef[T]) readEditor(e *Editor) T {
	v := e.GetValue(p.code)
	return T(v.AsBytes())
}
func (p BytesPropRef[T]) toValue(v T) values.Value { return values.Bytes([]byte(v)) }

// Set writes the typed value through the editor.
func (p BytesPropRef[T]) Set(e *Editor, v T) { e.SetValue(p.code, p.toValue(v)) }

// BindBytesProp binds an existing property and checks its compatibility with the
// byte-slice codec.
func BindBytesProp[T ~[]byte](schema *Schema, code uint64) BytesPropRef[T] {
	checkCodec(schema.MustPropByCode(code).AnyType(), values.BytesCodec[T]())
	return BytesPropRef[T]{code: code}
}

// NewBytesProp registers a byte-slice property and returns its typed accessor.
func NewBytesProp[T ~[]byte](schema *Schema, code uint64, name string, typ AnyType) BytesPropRef[T] {
	checkCodec(typ, values.BytesCodec[T]())
	NewProp(schema, code, name, typ, nil)
	return BytesPropRef[T]{code: code}
}
