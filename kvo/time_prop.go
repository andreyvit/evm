package kvo

import (
	"reflect"
	"time"

	"github.com/andreyvit/evm/values"
)

// TimePropRef returns time.Time directly, without parsing or reflection.
type TimePropRef struct{ code uint64 }

// Code returns the stable schema code for the timestamp property.
func (p TimePropRef) Code() uint64 { return p.code }

// Get reads the stored timestamp as a Go time.
func (p TimePropRef) Get(r Record) time.Time { return r.GetValue(p.code).AsTime() }
func (p TimePropRef) readEditor(e *Editor) time.Time {
	return e.GetValue(p.code).AsTime()
}
func (p TimePropRef) toValue(t time.Time) values.Value { return values.Time(t) }

// NewTimeProp declares a timestamp property using [TTimestamp].
func NewTimeProp(schema *Schema, code uint64, name string) TimePropRef {
	NewProp(schema, code, name, TTimestamp, nil)
	return TimePropRef{code}
}

// LegacyTimePropRef retains TTime's offset-microsecond word encoding.
type LegacyTimePropRef struct{ code uint64 }

// Code returns the stable schema code for the timestamp property.
func (p LegacyTimePropRef) Code() uint64 { return p.code }

// FromWord decodes the legacy offset-microsecond representation.
func (p LegacyTimePropRef) FromWord(v uint64) time.Time { return Uint64ToTime(v) }

// ToWord encodes a Go time in the legacy offset-microsecond representation.
func (p LegacyTimePropRef) ToWord(v time.Time) uint64 { return TimeToUint64(v) }

// Get reads the stored timestamp as a Go time.
func (p LegacyTimePropRef) Get(r Record) time.Time { return p.FromWord(r.GetValue(p.code).AsUint()) }
func (p LegacyTimePropRef) readEditor(e *Editor) time.Time {
	return p.FromWord(e.GetValue(p.code).AsUint())
}
func (p LegacyTimePropRef) toValue(v time.Time) values.Value { return values.Uint(p.ToWord(v)) }

// NewLegacyTimeProp declares a property using the legacy [TTime] wire format.
func NewLegacyTimeProp(schema *Schema, code uint64, name string) LegacyTimePropRef {
	NewProp(schema, code, name, TTime, nil)
	return LegacyTimePropRef{code}
}

// LegacyTimeCodec preserves TTime's offset-microsecond word representation.
// New persistent timestamps should use NewTimeProp and TTimestamp instead.
func LegacyTimeCodec() values.Codec[time.Time] {
	return values.Codec[time.Time]{
		Type:   reflect.TypeFor[time.Time](),
		Unpack: func(v values.Value) time.Time { return Uint64ToTime(v.AsUint()) },
		Pack:   func(t time.Time) values.Value { return values.Uint(TimeToUint64(t)) },
	}
}

// Named time types share time.Time's layout. Their custom MessagePack decoders
// remain in force; conversion here concerns the decoded native value only.
func nativeTimestampValue(v reflect.Value) time.Time {
	if v.Type() != reflect.TypeFor[time.Time]() {
		v = v.Convert(reflect.TypeFor[time.Time]())
	}
	return v.Interface().(time.Time)
}
