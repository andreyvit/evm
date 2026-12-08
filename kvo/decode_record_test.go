package kvo_test

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/andreyvit/evm/internal/statrow"
	"github.com/andreyvit/evm/kvo"
	"github.com/andreyvit/evm/kvo/codec/msgpack"
	"github.com/andreyvit/evm/kvo/codec/row2"
	"github.com/andreyvit/evm/nativebind"
)

type decodeRecordRow struct {
	Name   string    `kvo:"name" msgpack:"name"`
	Hidden []*string `kvo:"-"`
}
type decodeRecordPartialRow struct {
	Name   string    `kvo:"name" msgpack:"name"`
	Hidden []*string `kvo:"-" msgpack:"hidden"`
}
type decodeRecordAlternate struct {
	Label string `kvo:"name" msgpack:"label"`
}

func TestDecodeRecordRepresentations(t *testing.T) {
	schema := kvo.NewSchema()
	entity := kvo.NewEntityType(schema, "Row", reflect.TypeFor[decodeRecordRow](), reflect.TypeFor[decodeRecordAlternate]())
	name := kvo.NewStringProp[string](schema, 1, "name", kvo.TMachineString)
	model := kvo.NewModel(schema, entity, func(b *kvo.ModelBuilder) { b.Prop(name) })
	binding := kvo.Bind(reflect.TypeFor[decodeRecordRow](), model)
	alternate := kvo.Bind(reflect.TypeFor[decodeRecordAlternate](), model)
	text := "unmodeled"
	source := decodeRecordRow{Name: "original", Hidden: []*string{nil, &text, nil}}
	native := binding.Record(reflect.ValueOf(&source))
	for _, layout := range []row2.Layout{row2.Fast2, row2.Compact2} {
		raw := binding.Encode(nil, reflect.ValueOf(source), layout)
		for _, record := range []kvo.Record{binding.Encoded(row2.Trusted(raw)), kvo.Encoded(row2.Trusted(raw)), kvo.Encoded(row2.Trusted(raw)).WithModel(model).Fastest()} {
			result := decodeRecordRow{Name: "stale", Hidden: source.Hidden}
			if err := binding.TryDecodeRecord(record, reflect.ValueOf(&result).Elem()); err != nil {
				t.Fatal(err)
			}
			if result.Name != "original" || result.Hidden != nil {
				t.Fatalf("decoded %#v", result)
			}
		}
	}
	var result decodeRecordRow
	if err := binding.TryDecodeRecord(native, reflect.ValueOf(&result).Elem()); err != nil {
		t.Fatal(err)
	}
	if result.Hidden[1] != source.Hidden[1] || &result.Hidden[0] != &source.Hidden[0] {
		t.Fatal("native assignment lost aliases")
	}
	if native.Native() != &source {
		t.Fatal("native pointer identity changed")
	}
	raw := msgpack.Encode(nil, reflect.ValueOf(&source))
	if err := binding.TryDecodeRecord(binding.MessagePack(raw), reflect.ValueOf(&result).Elem()); err != nil {
		t.Fatal(err)
	}
	clear(raw)
	if result.Name != "original" || len(result.Hidden) != 3 || result.Hidden[0] != nil || result.Hidden[2] != nil || *result.Hidden[1] != "unmodeled" {
		t.Fatalf("MessagePack fields lost: %#v", result)
	}
	if result.Hidden[1] == source.Hidden[1] {
		t.Fatal("decoded pointer aliases source")
	}
	for _, record := range []kvo.Record{native, binding.MessagePack(msgpack.Encode(nil, reflect.ValueOf(&source)))} {
		var alt decodeRecordAlternate
		if err := alternate.TryDecodeRecord(record, reflect.ValueOf(&alt).Elem()); err != nil {
			t.Fatal(err)
		}
		if alt.Label != "original" {
			t.Fatal("alternate native field mapping", alt)
		}
	}
	// Partial model binding decodes same-type native/MessagePack (preserving hidden fields) and row2 snapshots.
	partialSchema := kvo.NewSchema()
	partialEntity := kvo.NewEntityType(partialSchema, "PartialRow", reflect.TypeFor[decodeRecordPartialRow]())
	partialName := kvo.NewStringProp[string](partialSchema, 1, "name", kvo.TMachineString)
	partialModel := kvo.NewModel(partialSchema, partialEntity, func(b *kvo.ModelBuilder) {
		b.Partial()
		b.Prop(partialName)
	})
	partialBinding := kvo.Bind(reflect.TypeFor[decodeRecordPartialRow](), partialModel)
	if !partialBinding.IsPartial() {
		t.Fatal("expected partial binding")
	}
	partialSource := decodeRecordPartialRow{Name: "original", Hidden: []*string{nil, &text, nil}}
	partialMP := msgpack.Encode(nil, reflect.ValueOf(&partialSource))
	var partialGot decodeRecordPartialRow
	if err := partialBinding.TryDecodeRecord(partialBinding.MessagePack(partialMP), reflect.ValueOf(&partialGot).Elem()); err != nil {
		t.Fatal(err)
	}
	clear(partialMP)
	if partialGot.Name != "original" || len(partialGot.Hidden) != 3 || *partialGot.Hidden[1] != "unmodeled" || partialGot.Hidden[1] == partialSource.Hidden[1] {
		t.Fatalf("partial MessagePack fields lost: %#v", partialGot)
	}
	row2Raw := bytes.Clone(binding.Encode(nil, reflect.ValueOf(source), row2.Compact2))
	if err := partialBinding.TryDecodeRecord(kvo.Encoded(row2.Trusted(row2Raw)), reflect.ValueOf(&partialGot).Elem()); err != nil {
		t.Fatal(err)
	}
	if partialGot.Name != "original" || partialGot.Hidden != nil {
		t.Fatalf("partial row2 decode: %#v", partialGot)
	}
	if err := binding.TryDecodeRecord(kvo.Encoded(row2.Trusted(row2Raw)), reflect.ValueOf(&result).Elem()); err != nil {
		t.Fatal(err)
	}
	clear(row2Raw)
	if result.Name != "original" {
		t.Fatal("decoded string borrows wire data")
	}
	for _, dst := range []reflect.Value{reflect.Value{}, reflect.ValueOf(source), reflect.ValueOf(&text).Elem()} {
		if err := binding.TryDecodeRecord(native, dst); err == nil {
			t.Fatal("invalid destination accepted")
		}
	}
	badSchema := kvo.NewSchema()
	badName := kvo.NewStringProp[string](badSchema, 1, "name", kvo.TMachineString)
	other := kvo.NewModel(badSchema, kvo.NewEntityType(badSchema, "Other", reflect.TypeFor[decodeRecordRow]()), func(b *kvo.ModelBuilder) { b.Prop(badName) })
	wrong := kvo.Bind(reflect.TypeFor[decodeRecordRow](), other).Record(reflect.ValueOf(&source))
	if err := binding.TryDecodeRecord(wrong, reflect.ValueOf(&result).Elem()); err == nil {
		t.Fatal("wrong model accepted")
	}
	corrupt := binding.MessagePack(msgpack.Encode(nil, reflect.ValueOf(map[string]any{"name": 123})))
	if err := binding.TryDecodeRecord(corrupt, reflect.ValueOf(&result).Elem()); err == nil {
		t.Fatal("invalid MessagePack field accepted")
	}
	if err := binding.TryDecodeRecord(kvo.Record{}, reflect.ValueOf(&result).Elem()); err == nil {
		t.Fatal("missing record accepted")
	}
}

func TestDecodeRecordGenerated(t *testing.T) {
	_, model := statrow.Model()
	base := kvo.Bind(reflect.TypeFor[statrow.State](), model)
	generated := base.WithGenerated(&statrow.Static, nativebind.StaticOnly)
	for _, source := range []*statrow.State{statrow.Sample(7), {}} {
		source.Key = 0 // Not stored by either codec.
		for _, tc := range recordContractCases(base, model) {
			t.Run(tc.name, func(t *testing.T) {
				for _, decode := range []func(kvo.Record, reflect.Value) error{base.TryDecodeRecord, generated.TryDecodeRecord} {
					got := *statrow.Sample(9)
					if err := decode(tc.open(source), reflect.ValueOf(&got).Elem()); err != nil {
						t.Fatal(err)
					}
					got.Created = got.Created.UTC()
					got.LastActivity = got.LastActivity.UTC()
					if !reflect.DeepEqual(got, *source) {
						t.Fatalf("got %#v, want %#v", got, *source)
					}
				}
			})
		}
	}
}
