package kvo_test

import (
	"reflect"
	"testing"

	"github.com/andreyvit/evm/kvo"
	"github.com/andreyvit/evm/kvo/codec/row2"
)

func TestRecordNativePointer(t *testing.T) {
	s := kvo.NewSchema()
	name := kvo.NewStringProp[string](s, 1, "name", kvo.TMachineString)
	m := kvo.NewModel(s, kvo.NewEntityType(s, "Row", reflect.TypeFor[decodeRecordRow]()), func(b *kvo.ModelBuilder) { b.Prop(name) })
	b := kvo.Bind(reflect.TypeFor[decodeRecordRow](), m)
	ps := kvo.NewSchema()
	pName := kvo.NewStringProp[string](ps, 1, "name", kvo.TMachineString)
	pm := kvo.NewModel(ps, kvo.NewEntityType(ps, "PartialRow", reflect.TypeFor[decodeRecordPartialRow]()), func(b *kvo.ModelBuilder) {
		b.Partial()
		b.Prop(pName)
	})
	pb := kvo.Bind(reflect.TypeFor[decodeRecordPartialRow](), pm)
	for _, ptr := range []*decodeRecordRow{nil, {Name: "live"}} {
		r := b.Record(reflect.ValueOf(ptr))
		if r.NativePointer() != ptr || r.Model() != m || r.Missing() != (ptr == nil) {
			t.Fatal("native pointer metadata lost")
		}
		if ptr == nil && r.Native() != nil {
			t.Fatal("Native changed missing-record behavior")
		}
		if ptr != nil {
			ptr.Name = "changed"
			if r.GetValue(1).AsString() != "changed" {
				t.Fatal("native alias lost")
			}
		}
	}
	for _, ptr := range []*decodeRecordPartialRow{nil, {Name: "live"}} {
		r := pb.Record(reflect.ValueOf(ptr))
		if r.NativePointer() != ptr || r.Model() != pm || r.Missing() != (ptr == nil) {
			t.Fatal("partial native pointer metadata lost")
		}
		if ptr == nil && r.Native() != nil {
			t.Fatal("Native changed missing-record behavior")
		}
		if ptr != nil {
			ptr.Name = "changed"
			if r.GetValue(1).AsString() != "changed" {
				t.Fatal("partial native alias lost")
			}
		}
	}
	raw := b.Encode(nil, reflect.ValueOf(decodeRecordRow{Name: "encoded"}), row2.Fast2)
	for _, r := range []kvo.Record{{}, b.Encoded(row2.Trusted(raw)), kvo.Encoded(row2.Trusted(raw))} {
		if r.NativePointer() != nil {
			t.Fatal("encoded record unexpectedly materialized")
		}
	}
}
