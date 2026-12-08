package kvo_test

import (
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andreyvit/evm/kvo"
	"github.com/andreyvit/evm/kvo/codec/msgpack"
	"github.com/andreyvit/evm/kvo/codec/row2"
	"github.com/andreyvit/evm/nativebind"
	"github.com/andreyvit/evm/values"
)

func expectPanicError(t *testing.T, target error, fn func(), wantSubstrings ...string) {
	t.Helper()
	var recovered any
	func() {
		defer func() { recovered = recover() }()
		fn()
	}()
	if recovered == nil {
		t.Fatalf("expected panic wrapping %v, got none", target)
	}
	err, ok := recovered.(error)
	if !ok || !errors.Is(err, target) {
		t.Fatalf("expected error wrapping %v, got %T: %v", target, recovered, recovered)
	}
	msg := err.Error()
	for _, want := range wantSubstrings {
		if !strings.Contains(msg, want) {
			t.Errorf("panic message %q missing substring %q", msg, want)
		}
	}
}

func expectNativeMappingPanic(t *testing.T, fn func(), wantSubstrings ...string) {
	t.Helper()
	expectPanicError(t, kvo.ErrNativeMapping, fn, wantSubstrings...)
}

type customTextLeaf struct {
	raw string
}

func (c customTextLeaf) MarshalText() ([]byte, error)  { return []byte(c.raw), nil }
func (c *customTextLeaf) UnmarshalText(b []byte) error { c.raw = string(b); return nil }

type testNativeSchema struct {
	fields map[reflect.Type]*nativebind.Struct
	types  map[reflect.Type]*values.Type
}

func (s testNativeSchema) NativeFields(t reflect.Type) *nativebind.Struct { return s.fields[t] }
func (s testNativeSchema) NativeType(t reflect.Type) *values.Type         { return s.types[t] }

func TestBindCompleteStructPasses(t *testing.T) {
	type InlineBase struct {
		BaseID  uint64 `kvo:"base_id" msgpack:"base_id"`
		TmpBase string `kvo:"-" msgpack:"-"`
		priv    int    `kvo:"-"`
	}
	type MappedEmbed struct {
		Score int64 `kvo:"score"`
	}
	type completeTagged struct {
		InlineBase  `kvo:",inline" msgpack:",inline"`
		MappedEmbed `kvo:"embed"`
		time.Time   `kvo:"at"`
		Name        string         `kvo:"name"`
		Custom      customTextLeaf `kvo:"custom"`
		IgnoredKVO  string         `kvo:"-"`
		IgnoredEDB  string         `edb:"-"`
		IgnoredMP   string         `kvo:"-" msgpack:"-"`
		unexported  int            `kvo:"-"`
	}

	s := kvo.NewSchema()
	embedEntity := kvo.NewEntityType(s, "embed", reflect.TypeFor[MappedEmbed]())
	rootEntity := kvo.NewEntityType(s, "complete_tagged", reflect.TypeFor[completeTagged]())

	score := kvo.NewSignedProp[int64](s, 1, "score", kvo.TInt64)
	baseID := kvo.NewUnsignedProp[uint64](s, 2, "base_id", kvo.TUint64)
	embedProp := kvo.NewProp(s, 3, "embed", embedEntity, nil)
	at := kvo.NewProp(s, 4, "at", kvo.TTimestamp, nil)
	name := kvo.NewStringProp[string](s, 5, "name", kvo.TMachineString)
	custom := kvo.NewProp(s, 6, "custom", kvo.TJSON, nil)

	embedModel := kvo.NewModel(s, embedEntity, func(b *kvo.ModelBuilder) {
		b.Prop(score)
	})
	rootModel := kvo.NewModel(s, rootEntity, func(b *kvo.ModelBuilder) {
		b.Prop(baseID)
		b.Prop(s.MustPropByCode(embedProp))
		b.Prop(s.MustPropByCode(at))
		b.Prop(name)
		b.Prop(s.MustPropByCode(custom))
	})

	if embedModel.IsPartial() || rootModel.IsPartial() {
		t.Fatal("complete models reported IsPartial() == true")
	}

	binding := kvo.Bind(reflect.TypeFor[completeTagged](), rootModel)
	if binding.IsPartial() {
		t.Fatal("complete binding reported IsPartial() == true")
	}
	want := completeTagged{
		InlineBase:  InlineBase{BaseID: 7},
		MappedEmbed: MappedEmbed{Score: 42},
		Time:        time.Unix(1700000000, 0).UTC(),
		Name:        "ok",
	}
	raw := binding.Encode(nil, reflect.ValueOf(want), row2.Compact2)
	var got completeTagged
	if err := binding.TryDecode(raw, reflect.ValueOf(&got).Elem()); err != nil {
		t.Fatal(err)
	}
	if got.BaseID != want.BaseID || got.Score != want.Score || !got.Time.Equal(want.Time) || got.Name != want.Name {
		t.Fatalf("roundtrip mismatch: got %+v, want %+v", got, want)
	}
}

func TestBindKVOIgnoreWithMsgpackTag(t *testing.T) {
	t.Run("kvo ignore without persisted msgpack tag allowed on complete model", func(t *testing.T) {
		type transientRow struct {
			ID         uint64 `kvo:"id" msgpack:"id"`
			PureKVO    string `kvo:"-"`
			PureEDB    string `edb:"-"`
			BothIgnore string `kvo:"-" msgpack:"-"`
			MPOpts     string `kvo:"-" msgpack:"-,omitempty"`
		}
		s := kvo.NewSchema()
		entity := kvo.NewEntityType(s, "TransientRow", reflect.TypeFor[transientRow]())
		id := kvo.NewUnsignedProp[uint64](s, 1, "id", kvo.TUint64)
		m := kvo.NewModel(s, entity, func(b *kvo.ModelBuilder) { b.Prop(id) })
		b := kvo.Bind(reflect.TypeFor[transientRow](), m)
		if b.IsPartial() {
			t.Fatal("expected complete binding")
		}
	})

	t.Run("kvo ignore with persisted msgpack tag panics on complete model and succeeds on partial model", func(t *testing.T) {
		type msgpackSecretRow struct {
			ID        uint64 `kvo:"id" msgpack:"id"`
			Secret    string `msgpack:"secret" kvo:"-"`
			LegacyEDB string `msgpack:"legacy" edb:"-"`
			OptOnly   string `msgpack:",omitempty" kvo:"-"`
		}
		s := kvo.NewSchema()
		entity := kvo.NewEntityType(s, "SecretRow", reflect.TypeFor[msgpackSecretRow]())
		id := kvo.NewUnsignedProp[uint64](s, 1, "id", kvo.TUint64)
		completeModel := kvo.NewModel(s, entity, func(b *kvo.ModelBuilder) { b.Prop(id) })

		expectNativeMappingPanic(t, func() {
			kvo.Bind(reflect.TypeFor[msgpackSecretRow](), completeModel)
		}, "SecretRow", "Secret", "LegacyEDB", "OptOnly")

		ps := kvo.NewSchema()
		pEntity := kvo.NewEntityType(ps, "PartialSecretRow", reflect.TypeFor[msgpackSecretRow]())
		pID := kvo.NewUnsignedProp[uint64](ps, 1, "id", kvo.TUint64)
		partialModel := kvo.NewModel(ps, pEntity, func(b *kvo.ModelBuilder) {
			b.Partial()
			b.Prop(pID)
		})
		pb := kvo.Bind(reflect.TypeFor[msgpackSecretRow](), partialModel)
		if !pb.IsPartial() {
			t.Fatal("expected partial binding")
		}
		raw := msgpack.Encode(nil, reflect.ValueOf(&msgpackSecretRow{ID: 42, Secret: "hidden"}))
		r := pb.MessagePack(raw)
		if got := r.Get(pID); got != 42 {
			t.Fatalf("got %d, want 42", got)
		}
	})
}

func TestBindCompleteFieldMapWithIgnoredAndUnexported(t *testing.T) {
	type emptyEmbed struct {
		mu sync.Mutex
	}
	type MappedChild struct {
		Val int64
	}
	type completeMapped struct {
		emptyEmbed
		MappedChild
		ID          uint64 `msgpack:"id"`
		SkipMP      string `msgpack:"-"`
		SkipMPOpts  string `msgpack:"-,omitempty"`
		SkipKVO     string `kvo:"-"`
		SkipKVOOpts string `kvo:"-,ignored"`
		SkipEDB     string `edb:"-"`
		cache       int
	}

	s := kvo.NewSchema()
	childEntity := kvo.NewEntityType(s, "mapped_child")
	rootEntity := kvo.NewEntityType(s, "complete_mapped")
	val := kvo.NewSignedProp[int64](s, 1, "val", kvo.TInt64)
	id := kvo.NewUnsignedProp[uint64](s, 2, "id", kvo.TUint64)
	childProp := kvo.NewProp(s, 3, "child", childEntity, nil)

	childModel := kvo.NewModel(s, childEntity, func(b *kvo.ModelBuilder) { b.Prop(val) })
	childModel.RegisterNativeType(reflect.TypeFor[MappedChild](), map[kvo.PropCode]string{val.Code(): "Val"})

	rootModel := kvo.NewModel(s, rootEntity, func(b *kvo.ModelBuilder) {
		b.Prop(id)
		b.Prop(s.MustPropByCode(childProp))
	})
	rootModel.RegisterNativeType(reflect.TypeFor[completeMapped](), map[kvo.PropCode]string{
		id.Code(): "ID",
		childProp: "MappedChild",
	})

	binding := kvo.Bind(reflect.TypeFor[completeMapped](), rootModel)
	want := &completeMapped{MappedChild: MappedChild{Val: 9}, ID: 12}
	raw := binding.Encode(nil, reflect.ValueOf(want).Elem(), row2.Fast2)
	var got completeMapped
	if err := binding.TryDecode(raw, reflect.ValueOf(&got).Elem()); err != nil {
		t.Fatal(err)
	}
	if got.ID != 12 || got.Val != 9 {
		t.Fatalf("got ID=%d Val=%d", got.ID, got.Val)
	}
}

func TestBindMissingTopLevelFieldsPanicsUnlessPartial(t *testing.T) {
	type partialStruct struct {
		ID   uint64 `msgpack:"id"`
		Baz  string `msgpack:"baz"`
		Qux  int64  `msgpack:"qux"`
		Skip string `msgpack:"-"`
		priv int
	}

	s := kvo.NewSchema()
	entity := kvo.NewEntityType(s, "Foo")
	id := kvo.NewUnsignedProp[uint64](s, 1, "id", kvo.TUint64)
	m := kvo.NewModel(s, entity, func(b *kvo.ModelBuilder) { b.Prop(id) })
	m.RegisterNativeType(reflect.TypeFor[partialStruct](), map[kvo.PropCode]string{id.Code(): "ID"})

	expectNativeMappingPanic(t, func() {
		kvo.Bind(reflect.TypeFor[partialStruct](), m)
	}, "partialStruct", "Foo", "Baz", "Qux")

	// BindFields also enforces completeness on a non-partial model.
	expectNativeMappingPanic(t, func() {
		kvo.BindFields(reflect.TypeFor[partialStruct](), m, kvo.FieldMap{
			reflect.TypeFor[partialStruct](): {id.Code(): "ID"},
		})
	}, "partialStruct", "Foo", "Baz", "Qux")

	// Second Bind call still panics (failed Bind must not cache a broken binding).
	expectNativeMappingPanic(t, func() {
		kvo.Bind(reflect.TypeFor[partialStruct](), m)
	}, "Baz", "Qux")

	// Marking the model Partial allows Bind and BindFields.
	ps := kvo.NewSchema()
	pEntity := kvo.NewEntityType(ps, "PartialFoo")
	pID := kvo.NewUnsignedProp[uint64](ps, 1, "id", kvo.TUint64)
	pm := kvo.NewModel(ps, pEntity, func(b *kvo.ModelBuilder) {
		b.Partial()
		b.Prop(pID)
	})
	pm.RegisterNativeType(reflect.TypeFor[partialStruct](), map[kvo.PropCode]string{pID.Code(): "ID"})

	pb := kvo.Bind(reflect.TypeFor[partialStruct](), pm)
	if !pb.IsPartial() {
		t.Fatal("expected IsPartial() == true")
	}
	rec := pb.Record(reflect.ValueOf(&partialStruct{ID: 77, Baz: "secret"}))
	if got := rec.Get(pID); got != 77 {
		t.Fatalf("got %d, want 77", got)
	}
	pbf := kvo.BindFields(reflect.TypeFor[partialStruct](), pm, kvo.FieldMap{
		reflect.TypeFor[partialStruct](): {pID.Code(): "ID"},
	})
	if !pbf.IsPartial() || pbf.Record(reflect.ValueOf(&partialStruct{ID: 88})).Get(pID) != 88 {
		t.Fatal("BindFields on partial model failed")
	}
}

func TestBindMissingEmbeddedFieldsPanics(t *testing.T) {
	t.Run("exported embedded struct", func(t *testing.T) {
		type Base struct {
			Extra string
		}
		type Row struct {
			Base
			ID uint64
		}
		s := kvo.NewSchema()
		entity := kvo.NewEntityType(s, "RowWithEmbed")
		id := kvo.NewUnsignedProp[uint64](s, 1, "id", kvo.TUint64)
		m := kvo.NewModel(s, entity, func(b *kvo.ModelBuilder) { b.Prop(id) })
		m.RegisterNativeType(reflect.TypeFor[Row](), map[kvo.PropCode]string{id.Code(): "ID"})

		expectNativeMappingPanic(t, func() {
			kvo.Bind(reflect.TypeFor[Row](), m)
		}, "RowWithEmbed", "Base.Extra")
	})

	t.Run("unexported embedded struct with exported field", func(t *testing.T) {
		type hiddenBase struct {
			Promoted string
		}
		type Row struct {
			hiddenBase
			ID uint64
		}
		s := kvo.NewSchema()
		entity := kvo.NewEntityType(s, "RowWithUnexportedEmbed")
		id := kvo.NewUnsignedProp[uint64](s, 1, "id", kvo.TUint64)
		m := kvo.NewModel(s, entity, func(b *kvo.ModelBuilder) { b.Prop(id) })
		m.RegisterNativeType(reflect.TypeFor[Row](), map[kvo.PropCode]string{id.Code(): "ID"})

		expectNativeMappingPanic(t, func() {
			kvo.Bind(reflect.TypeFor[Row](), m)
		}, "RowWithUnexportedEmbed", "Promoted")
	})

	t.Run("unmapped anonymous time.Time", func(t *testing.T) {
		type Row struct {
			time.Time
			ID uint64
		}
		s := kvo.NewSchema()
		entity := kvo.NewEntityType(s, "RowWithTime")
		id := kvo.NewUnsignedProp[uint64](s, 1, "id", kvo.TUint64)
		m := kvo.NewModel(s, entity, func(b *kvo.ModelBuilder) { b.Prop(id) })
		m.RegisterNativeType(reflect.TypeFor[Row](), map[kvo.PropCode]string{id.Code(): "ID"})

		expectNativeMappingPanic(t, func() {
			kvo.Bind(reflect.TypeFor[Row](), m)
		}, "RowWithTime", "Time")
	})
}

func TestBindMissingNestedEntityFieldPanics(t *testing.T) {
	type incompleteChild struct {
		A      int64  `msgpack:"a"`
		Secret string `msgpack:"secret"`
	}
	type parentDirect struct {
		Child incompleteChild
	}
	type parentPointer struct {
		Child *incompleteChild
	}
	type parentList struct {
		Items []incompleteChild
	}
	type parentMap struct {
		ByKey map[string]incompleteChild
	}

	build := func(partialChild bool) (*kvo.Schema, *kvo.EntityType, kvo.PropCode) {
		s := kvo.NewSchema()
		childEntity := kvo.NewEntityType(s, "ChildModel")
		a := kvo.NewSignedProp[int64](s, 1, "a", kvo.TInt64)
		cm := kvo.NewModel(s, childEntity, func(b *kvo.ModelBuilder) {
			if partialChild {
				b.Partial()
			}
			b.Prop(a)
		})
		cm.RegisterNativeType(reflect.TypeFor[incompleteChild](), map[kvo.PropCode]string{a.Code(): "A"})
		return s, childEntity, a.Code()
	}

	cases := []struct {
		name      string
		parentTyp reflect.Type
		fieldName string
		propType  func(child *kvo.EntityType) kvo.AnyType
	}{
		{"direct", reflect.TypeFor[parentDirect](), "Child", func(c *kvo.EntityType) kvo.AnyType { return c }},
		{"pointer", reflect.TypeFor[parentPointer](), "Child", func(c *kvo.EntityType) kvo.AnyType { return c }},
		{"list", reflect.TypeFor[parentList](), "Items", func(c *kvo.EntityType) kvo.AnyType { return kvo.ListOf(c) }},
		{"map", reflect.TypeFor[parentMap](), "ByKey", func(c *kvo.EntityType) kvo.AnyType { return kvo.MapOf(kvo.TMachineString, c) }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, childEntity, _ := build(false)
			parentEntity := kvo.NewEntityType(s, "ParentModel")
			pCode := kvo.NewProp(s, 2, "child", tc.propType(childEntity), nil)
			pm := kvo.NewModel(s, parentEntity, func(b *kvo.ModelBuilder) {
				b.Prop(s.MustPropByCode(pCode))
			})
			pm.RegisterNativeType(tc.parentTyp, map[kvo.PropCode]string{pCode: tc.fieldName})

			expectNativeMappingPanic(t, func() {
				kvo.Bind(tc.parentTyp, pm)
			}, "incompleteChild", "ChildModel", "Secret")

			// Partial parent succeeds on incomplete nested entities.
			ps, pChildEntity, _ := build(true)
			pParentEntity := kvo.NewEntityType(ps, "PartialParentModel")
			ppCode := kvo.NewProp(ps, 2, "child", tc.propType(pChildEntity), nil)
			ppm := kvo.NewModel(ps, pParentEntity, func(b *kvo.ModelBuilder) {
				b.Partial()
				b.Prop(ps.MustPropByCode(ppCode))
			})
			ppm.RegisterNativeType(tc.parentTyp, map[kvo.PropCode]string{ppCode: tc.fieldName})
			pb := kvo.Bind(tc.parentTyp, ppm)
			if !pb.IsPartial() {
				t.Fatal("expected IsPartial() == true")
			}
		})
	}
}

func TestPartialModelBindingAndCodecGuards(t *testing.T) {
	if (*kvo.Model)(nil).IsPartial() {
		t.Fatal("nil model reported IsPartial() == true")
	}
	if (*kvo.Binding)(nil).IsPartial() {
		t.Fatal("nil binding reported IsPartial() == true")
	}

	type partialOrder struct {
		ID     uint64 `kvo:"id" msgpack:"id"`
		Secret string `kvo:"-" msgpack:"secret"`
	}

	s := kvo.NewSchema()
	entity := kvo.NewEntityType(s, "PartialOrder", reflect.TypeFor[partialOrder]())
	id := kvo.NewUnsignedProp[uint64](s, 1, "id", kvo.TUint64)
	m := kvo.NewModel(s, entity, func(b *kvo.ModelBuilder) {
		b.Partial()
		b.Prop(id)
	})

	if !m.IsPartial() {
		t.Fatal("expected m.IsPartial() == true")
	}

	b := kvo.Bind(reflect.TypeFor[partialOrder](), m)
	if !b.IsPartial() {
		t.Fatal("expected b.IsPartial() == true")
	}

	// All view/projection methods work cleanly on a partial *Binding.
	src := &partialOrder{ID: 99, Secret: "keep"}
	rec := b.Record(reflect.ValueOf(src))
	if got := rec.Get(id); got != 99 {
		t.Fatalf("Record.Get = %d, want 99", got)
	}
	mpRaw := msgpack.Encode(nil, reflect.ValueOf(src))
	mpRec := b.MessagePack(mpRaw)
	if got := mpRec.Get(id); got != 99 {
		t.Fatalf("MessagePack.Get = %d, want 99", got)
	}
	if !b.DirectMessagePack() {
		t.Fatal("expected DirectMessagePack() == true")
	}
	if b.NativeFieldIndex(id.Code()) != 0 {
		t.Fatalf("NativeFieldIndex = %d, want 0", b.NativeFieldIndex(id.Code()))
	}
	if !b.HasNativeField(0) || b.HasNativeField(1) {
		t.Fatal("HasNativeField mismatch")
	}
	var decodedID uint64
	b.DecodeProperty(reflect.ValueOf(&decodedID).Elem(), mpRec, id.Code())
	if decodedID != 99 {
		t.Fatalf("DecodeProperty = %d, want 99", decodedID)
	}
	decodedID = 0
	if err := b.TryDecodeProperty(reflect.ValueOf(&decodedID).Elem(), mpRec, id.Code()); err != nil || decodedID != 99 {
		t.Fatalf("TryDecodeProperty = %d, err = %v", decodedID, err)
	}
	var decodedOrder partialOrder
	if err := b.TryDecodeRecord(mpRec, reflect.ValueOf(&decodedOrder).Elem()); err != nil {
		t.Fatalf("TryDecodeRecord(MessagePack): %v", err)
	}
	if decodedOrder.ID != 99 || decodedOrder.Secret != "keep" {
		t.Fatalf("TryDecodeRecord(MessagePack) = %+v", decodedOrder)
	}
	// TryDecodeRecord also decodes modeled row2 snapshots cleanly on a partial binding.
	snap := rec.Snapshot()
	var fromSnap partialOrder
	if err := b.TryDecodeRecord(kvo.Encoded(snap).WithModel(m), reflect.ValueOf(&fromSnap).Elem()); err != nil {
		t.Fatalf("TryDecodeRecord(row2): %v", err)
	}
	if fromSnap.ID != 99 {
		t.Fatalf("TryDecodeRecord(row2) = %+v", fromSnap)
	}

	// WithGenerated and WithNativeSchema work on partial bindings and preserve IsPartial.
	withGen := b.WithGenerated(nil, nativebind.Automatic)
	if !withGen.IsPartial() || withGen.Record(reflect.ValueOf(src)).Get(id) != 99 {
		t.Fatal("WithGenerated on partial binding failed")
	}
	typ := reflect.TypeFor[partialOrder]()
	ns := testNativeSchema{
		fields: map[reflect.Type]*nativebind.Struct{typ: nativebind.BindFields(typ, nil, nativebind.Automatic)},
		types:  map[reflect.Type]*values.Type{typ: values.NewType("test.PartialOrder", values.Pointer)},
	}
	withNS := b.WithNativeSchema(ns)
	if !withNS.IsPartial() || withNS.Record(reflect.ValueOf(src)).NativeType() != ns.types[typ] {
		t.Fatal("WithNativeSchema on partial binding failed")
	}

	// All full-row packed codec methods reject a partial *Binding with ErrPartialModel.
	expectPanicError(t, kvo.ErrPartialModel, func() {
		b.Encode(nil, reflect.ValueOf(*src), row2.Compact2)
	}, "PartialOrder")
	if _, err := b.TryEncode(nil, reflect.ValueOf(*src), row2.Compact2); !errors.Is(err, kvo.ErrPartialModel) {
		t.Fatalf("TryEncode err = %v, want ErrPartialModel", err)
	}
	var dst partialOrder
	expectPanicError(t, kvo.ErrPartialModel, func() {
		b.Decode(snap.Raw(), reflect.ValueOf(&dst).Elem())
	}, "PartialOrder")
	if err := b.TryDecode(snap.Raw(), reflect.ValueOf(&dst).Elem()); !errors.Is(err, kvo.ErrPartialModel) {
		t.Fatalf("TryDecode err = %v, want ErrPartialModel", err)
	}
	expectPanicError(t, kvo.ErrPartialModel, func() {
		b.Validate(snap.Raw())
	}, "PartialOrder")
	if err := b.TryValidate(snap.Raw()); !errors.Is(err, kvo.ErrPartialModel) {
		t.Fatalf("TryValidate err = %v, want ErrPartialModel", err)
	}
	expectPanicError(t, kvo.ErrPartialModel, func() {
		b.Encoded(snap)
	}, "PartialOrder")
	expectPanicError(t, kvo.ErrPartialModel, func() {
		b.Generate("kvo_test", "PartialOrderBinding")
	}, "PartialOrder")
	if _, err := b.TryGenerate("kvo_test", "PartialOrderBinding"); !errors.Is(err, kvo.ErrPartialModel) {
		t.Fatalf("TryGenerate err = %v, want ErrPartialModel", err)
	}
}

func TestCompleteParentReferencingPartialChildPanicsInBind(t *testing.T) {
	type childStruct struct {
		N int64 `kvo:"n"`
	}
	type parentStruct struct {
		ID    uint64      `kvo:"id"`
		Child childStruct `kvo:"child"`
	}
	type parentListStruct struct {
		ID       uint64        `kvo:"id"`
		Children []childStruct `kvo:"children"`
	}

	s := kvo.NewSchema()
	childEntity := kvo.NewEntityType(s, "PartialChild", reflect.TypeFor[childStruct]())
	parentEntity := kvo.NewEntityType(s, "CompleteParent", reflect.TypeFor[parentStruct]())
	parentListEntity := kvo.NewEntityType(s, "CompleteParentList", reflect.TypeFor[parentListStruct]())

	n := kvo.NewSignedProp[int64](s, 1, "n", kvo.TInt64)
	id := kvo.NewUnsignedProp[uint64](s, 2, "id", kvo.TUint64)
	childProp := kvo.NewProp(s, 3, "child", childEntity, nil)
	childrenProp := kvo.NewProp(s, 4, "children", kvo.ListOf(childEntity), nil)

	childModel := kvo.NewModel(s, childEntity, func(b *kvo.ModelBuilder) {
		b.Partial()
		b.Prop(n)
	})
	parentModel := kvo.NewModel(s, parentEntity, func(b *kvo.ModelBuilder) {
		b.Prop(id)
		b.Prop(s.MustPropByCode(childProp))
	})
	parentListModel := kvo.NewModel(s, parentListEntity, func(b *kvo.ModelBuilder) {
		b.Prop(id)
		b.Prop(s.MustPropByCode(childrenProp))
	})

	if !childModel.IsPartial() || parentModel.IsPartial() || parentListModel.IsPartial() {
		t.Fatal("unexpected IsPartial() state")
	}

	expectNativeMappingPanic(t, func() {
		kvo.Bind(reflect.TypeFor[parentStruct](), parentModel)
	}, "partial", "PartialChild", "Partial")

	expectNativeMappingPanic(t, func() {
		kvo.Bind(reflect.TypeFor[parentListStruct](), parentListModel)
	}, "partial", "PartialChild", "Partial")

	// Partial parents succeed when referencing a partial child.
	ps := kvo.NewSchema()
	pChildEntity := kvo.NewEntityType(ps, "PartialChild", reflect.TypeFor[childStruct]())
	pParentEntity := kvo.NewEntityType(ps, "PartialParent", reflect.TypeFor[parentStruct]())
	pParentListEntity := kvo.NewEntityType(ps, "PartialParentList", reflect.TypeFor[parentListStruct]())

	pn := kvo.NewSignedProp[int64](ps, 1, "n", kvo.TInt64)
	pid := kvo.NewUnsignedProp[uint64](ps, 2, "id", kvo.TUint64)
	pChildProp := kvo.NewProp(ps, 3, "child", pChildEntity, nil)
	pChildrenProp := kvo.NewProp(ps, 4, "children", kvo.ListOf(pChildEntity), nil)

	kvo.NewModel(ps, pChildEntity, func(b *kvo.ModelBuilder) {
		b.Partial()
		b.Prop(pn)
	})
	pParentModel := kvo.NewModel(ps, pParentEntity, func(b *kvo.ModelBuilder) {
		b.Partial()
		b.Prop(pid)
		b.Prop(ps.MustPropByCode(pChildProp))
	})
	pParentListModel := kvo.NewModel(ps, pParentListEntity, func(b *kvo.ModelBuilder) {
		b.Partial()
		b.Prop(pid)
		b.Prop(ps.MustPropByCode(pChildrenProp))
	})

	pb := kvo.Bind(reflect.TypeFor[parentStruct](), pParentModel)
	if !pb.IsPartial() {
		t.Fatal("expected IsPartial() == true")
	}
	r := pb.Record(reflect.ValueOf(&parentStruct{ID: 1, Child: childStruct{N: 5}}))
	if got := r.Child(row2.Step{Key: pChildProp}).Get(pn); got != 5 {
		t.Fatalf("got %d, want 5", got)
	}
	plb := kvo.Bind(reflect.TypeFor[parentListStruct](), pParentListModel)
	if !plb.IsPartial() {
		t.Fatal("expected IsPartial() == true")
	}
}
