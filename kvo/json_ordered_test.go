package kvo

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/andreyvit/evm/kvo/codec/msgpack"
	"github.com/andreyvit/evm/kvo/codec/row2"
	"github.com/andreyvit/evm/values"
)

type patchAmount int64

func (v patchAmount) IsValid() bool { return v != -1 }
func (v patchAmount) MarshalJSON() ([]byte, error) {
	if !v.IsValid() {
		return []byte("null"), nil
	}
	return json.Marshal(strconv.FormatInt(int64(v), 10))
}
func (v *patchAmount) UnmarshalJSON(raw []byte) error {
	if string(raw) == "null" {
		*v = -1
		return nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return err
	}
	n, err := strconv.ParseInt(s, 10, 64)
	*v = patchAmount(n)
	return err
}

type patchRounded int64

func (v patchRounded) MarshalJSON() ([]byte, error) { return json.Marshal(int64(v) / 10) }
func (v *patchRounded) UnmarshalJSON(raw []byte) error {
	var n int64
	err := json.Unmarshal(raw, &n)
	*v = patchRounded(n * 10)
	return err
}

type patchKey uint64

func (k patchKey) MarshalText() ([]byte, error) { return []byte(fmt.Sprintf("id-%x", uint64(k))), nil }
func (k *patchKey) UnmarshalText(raw []byte) error {
	s, ok := strings.CutPrefix(string(raw), "id-")
	if !ok {
		return fmt.Errorf("expected id-")
	}
	n, err := strconv.ParseUint(s, 16, 64)
	*k = patchKey(n)
	return err
}

func declareJSONTestProp(s *Schema, code uint64, name string, typ AnyType) PropImpl {
	return s.MustPropByCode(NewProp(s, code, name, typ, nil))
}

func orderedJSONModel() *Model {
	s := NewSchema()
	nestedType := NewEntityType(s, "nested")
	NewModel(s, nestedType, func(b *ModelBuilder) {
		b.Prop(declareJSONTestProp(s, 21, "zulu", TBool), PresenceIsSignificant)
		b.Prop(declareJSONTestProp(s, 20, "alpha", TMachineString))
	})
	amount := NewScalarSubtype[patchAmount]("amount", TInt64)
	rounded := NewScalarSubtype[patchRounded]("rounded", TInt64)
	key := NewScalarSubtype[patchKey]("key", TUint64)
	return NewModel(s, NewEntityType(s, "root"), func(b *ModelBuilder) {
		b.Prop(declareJSONTestProp(s, 8, "zeta", TInt64))
		b.Prop(declareJSONTestProp(s, 1, "child", nestedType))
		b.Prop(declareJSONTestProp(s, 2, "flag", TBool), PresenceIsSignificant)
		b.Prop(declareJSONTestProp(s, 3, "text", TMachineString), PresenceIsSignificant)
		b.Prop(declareJSONTestProp(s, 4, "bytes", TBytes), PresenceIsSignificant)
		b.Prop(declareJSONTestProp(s, 5, "empty_child", nestedType), PresenceIsSignificant)
		b.Prop(declareJSONTestProp(s, 6, "list", ListOf(nestedType)), PresenceIsSignificant)
		b.Prop(declareJSONTestProp(s, 7, "counts", MapOf(TMachineString, TInt64)), KeepDictionaryZeroValues|PresenceIsSignificant)
		b.Prop(declareJSONTestProp(s, 9, "empty_map", MapOf(TMachineString, TInt64)), PresenceIsSignificant)
		b.Prop(declareJSONTestProp(s, 10, "amount", amount))
		b.Prop(declareJSONTestProp(s, 11, "invalid", amount))
		b.Prop(declareJSONTestProp(s, 12, "rounded", rounded))
		b.Prop(declareJSONTestProp(s, 13, "extra", TJSON))
		b.Prop(declareJSONTestProp(s, 14, "hidden", TMachineString), DoNotExposeToEVMGuests)
		b.Prop(declareJSONTestProp(s, 15, "keys", MapOf(key, TMachineString)))
		b.Prop(declareJSONTestProp(s, 16, "timestamp", TTimestamp))
		b.Prop(declareJSONTestProp(s, 17, "legacy_time", TTime))
		b.Prop(declareJSONTestProp(s, 18, "ratio", TFloat32))
		b.Prop(declareJSONTestProp(s, 19, "absent", TInt64), PresenceIsSignificant)
	})
}

func applyTestJSON(t *testing.T, ed *Editor, model *Model, raw string, opts ApplyJSONOptions) {
	t.Helper()
	if err := ApplyJSON(ed, model, []byte(raw), opts); err != nil {
		t.Fatal(err)
	}
}

func marshalOrdered(t *testing.T, r Record, model *Model, opts JSONOptions) string {
	t.Helper()
	obj, err := r.TryToOrderedJSON(model, opts)
	if err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(obj)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestOrderedJSONAndPatch(t *testing.T) {
	model := orderedJSONModel()
	for _, layout := range []row2.Layout{row2.Compact2, row2.Fast2} {
		t.Run(layout.String(), func(t *testing.T) {
			var w row2.Writer
			w.Begin(0, "", row2.Object, layout)
			w.Begin(1, "", row2.Object, layout)
			w.Put(25, "", values.Bytes([]byte{255, 4}), row2.Data)
			w.Finish(true)
			w.Put(12, "", values.Int(37), row2.Signed)
			w.Put(90, "", values.Uint(41), row2.Word)
			w.PutPresent(91, "", values.Value{}, row2.Word)
			w.Put(92, "", values.Bytes([]byte{0, 255, 1}), row2.Data)
			w.Finish(true)
			ed := Encoded(row2.Open(w.BytesWritten())).Edit()
			opts := ApplyJSONOptions{IgnoreMetadataPrefix: "_", IncludeUnexposedToEVMGuests: true}
			applyTestJSON(t, ed, model, `{
				"_mod": 5, "zeta": 9007199254740993, "child": {"alpha":"nested","zulu":false},
				"flag": false, "text": "", "bytes": "", "empty_child": {}, "list": [],
				"counts": {"z":0,"a":2}, "empty_map": {}, "amount":"0", "invalid":null,
				"hidden":"secret", "extra":{"big":18446744073709551615, "exp":1e999}, "keys":{"id-ff":"value"}
			}`, opts)
			record := ed.Record()
			output := JSONOptions{OmitZero: true, IncludeUnknown: true}
			got := marshalOrdered(t, record, model, output)
			want := `{"zeta":9007199254740993,"child":{"zulu":false,"alpha":"nested","#25":"/wQ="},"flag":false,"text":"","bytes":"","empty_child":{},"list":[],"counts":{"a":2,"z":0},"empty_map":{},"amount":"0","rounded":3,"extra":{"big":18446744073709551615,"exp":1e999},"keys":{"id-ff":"value"},"#90":41,"#91":0,"#92":"AP8B"}`
			if got != want {
				t.Fatalf("got  %s\nwant %s", got, want)
			}
			full := marshalOrdered(t, record, model, JSONOptions{IncludeUnexposedToEVMGuests: true, IncludeUnknown: true})
			for _, want := range []string{`"invalid":null`, `"hidden":"secret"`, `"absent":null`, `"empty_child":{"zulu":null,"alpha":""}`} {
				if !strings.Contains(full, want) {
					t.Fatalf("full output lacks %s: %s", want, full)
				}
			}
			// A freshly opened editor must preserve untouched physical fields and
			// lossy native values while accepting equivalent decimal spellings.
			ed = record.Edit()
			opts.Current = record
			before := bytes.Clone(record.Snapshot().Raw())
			applyTestJSON(t, ed, model, strings.Replace(got, `"rounded":3`, `"rounded":3.0`, 1), opts)
			if !bytes.Equal(before, ed.Snapshot().Raw()) || ed.Changes() != 0 {
				t.Fatal("round-trip rewrote a row")
			}

			applyTestJSON(t, ed, model, `{
				"child":{"alpha":"updated"}, "flag":null, "text":null, "bytes":null, "empty_child":null,
				"list":[{"zulu":true,"alpha":"item"}], "counts":{"new":0}, "amount":null,
				"timestamp":"1800-02-03T00:00:00.123456789Z", "legacy_time":"2024-02-03T00:00:00.123456Z",
				"extra":{"new":true}, "ratio":0.5, "#92":null
			}`, opts)
			record = ed.Record()
			for _, code := range []uint64{2, 3, 4, 5, 92} {
				if record.Has(code) {
					t.Errorf("code %d was not deleted", code)
				}
			}
			if record.GetValue(10).AsInt() != -1 || record.GetValue(12).AsInt() != 37 {
				t.Fatal("custom scalar was not cleared or the untouched value drifted")
			}
			got = marshalOrdered(t, record, model, output)
			for _, want := range []string{`"child":{"zulu":false,"alpha":"updated","#25":"/wQ="}`,
				`"list":[{"zulu":true,"alpha":"item"}]`, `"counts":{"new":0}`, `"ratio":0.5`,
				`"timestamp":"1800-02-03T00:00:00.123456789Z"`, `"legacy_time":"2024-02-03T00:00:00.123456Z"`, `"extra":{"new":true}`} {
				if !strings.Contains(got, want) {
					t.Fatalf("patch output lacks %s: %s", want, got)
				}
			}
			if strings.Contains(got, `"amount"`) {
				t.Fatalf("invalid amount is still visible with OmitZero: %s", got)
			}

			ed = record.Edit()
			applyTestJSON(t, ed, model, `{"child":{"#25":null},"list":null,"counts":null,"extra":null}`, ApplyJSONOptions{})
			got = marshalOrdered(t, ed.Record(), model, output)
			for _, name := range []string{`"#25"`, `"list"`, `"counts"`, `"extra"`} {
				if strings.Contains(got, name) {
					t.Fatalf("cleared property %s still present: %s", name, got)
				}
			}
		})
	}
}

func TestApplyJSONSkipsUnchangedRecordListWithZerosOmitted(t *testing.T) {
	model := orderedJSONModel()
	var w row2.Writer
	w.Begin(0, "", row2.Object, row2.Compact2)
	w.Begin(6, "", row2.List, row2.Compact2)
	w.Begin(0, "", row2.Object, row2.Compact2)
	w.Put(20, "", values.String("item"), row2.Data)
	w.Put(25, "", values.Uint(41), row2.Word)
	w.Finish(true)
	w.Finish(true)
	w.Finish(true)
	r := Encoded(row2.Open(w.BytesWritten()))
	for _, omit := range []bool{false, true} {
		opts := JSONOptions{OmitZero: omit, IncludeUnknown: true}
		obj, err := r.TryToOrderedJSON(model, opts)
		if err != nil {
			t.Fatal(err)
		}
		for _, field := range obj {
			if field.Name != "list" {
				continue
			}
			raw, err := json.Marshal(OrderedObject{field})
			if err != nil {
				t.Fatal(err)
			}
			ed := r.Edit()
			applyTestJSON(t, ed, model, string(raw), ApplyJSONOptions{Current: r})
			if ed.Changes() != 0 || !bytes.Equal(ed.Snapshot().Raw(), r.Snapshot().Raw()) {
				t.Fatalf("list from OmitZero=%v was rewritten", omit)
			}
		}
	}
}

func TestOrderedJSONWithoutModel(t *testing.T) {
	var w row2.Writer
	w.Begin(0, "", row2.Object, row2.Fast2)
	w.Put(5, "", values.Uint(18446744073709551615), row2.Word)
	w.PutPresent(7, "", values.Value{}, row2.Word)
	w.Put(8, "", values.Bytes([]byte{255, 0}), row2.Data)
	w.Finish(true)
	ed := Encoded(row2.Open(w.BytesWritten())).Edit()
	opts := JSONOptions{OmitZero: true, IncludeUnknown: true}
	got := marshalOrdered(t, ed.Record(), nil, opts)
	if want := `{"#5":18446744073709551615,"#7":0,"#8":"/wA="}`; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
	applyTestJSON(t, ed, nil, got, ApplyJSONOptions{})
	err := ApplyJSON(ed, nil, []byte(`{"#01":null,"#1":null}`), ApplyJSONOptions{})
	if err == nil || !strings.Contains(err.Error(), `"#01" and "#1" both refer to #1`) {
		t.Fatalf("accepted duplicate raw code: %v", err)
	}
	if ed.Changes() != 0 {
		t.Fatal("raw round-trip touched editor")
	}
	if err := ApplyJSON(ed, nil, []byte(`{"#5":18446744073709551614}`), ApplyJSONOptions{}); err == nil || !strings.Contains(err.Error(), "set to null to delete") {
		t.Fatalf("accepted changed raw field: %v", err)
	}
	applyTestJSON(t, ed, nil, `{"#5":null,"#7":null,"#8":null}`, ApplyJSONOptions{})
	if got := marshalOrdered(t, ed.Record(), nil, opts); got != "{}" {
		t.Fatalf("raw deletes left %s", got)
	}
	if _, err := ed.Record().TryToOrderedJSON(nil, JSONOptions{}); err == nil {
		t.Fatal("ordered JSON without model must opt into unknowns")
	}
}

func TestApplyJSONRejectsInvalidPatches(t *testing.T) {
	model := orderedJSONModel()
	for _, tt := range []struct {
		raw, want string
	}{
		{`[]`, "expected a JSON object"},
		{`null`, "expected a JSON object"},
		{`{} {}`, "unexpected data"},
		{`{} trailing`, "unexpected data"},
		{`{"flag":false,"fl\u0061g":true}`, "duplicate JSON object key"},
		{`{"extra":[{"k":null,"k":2}]}`, "duplicate JSON object key"},
		{`{"missing":true}`, "unknown property"},
		{`{"hidden":"no"}`, "unknown property"},
		{`{"#14":null}`, "is declared in model"},
		{`{"#-5":null}`, "decimal property code"},
		{`{"#18446744073709551616":null}`, "decimal property code"},
		{`{"#99":4}`, "set to null to delete"},
		{`{"child":[]}`, "expected a JSON object"},
		{`{"list":{}}`, "expected a JSON array"},
		{`{"keys":[]}`, "expected a JSON object"},
		{`{"keys":{"id-1":""}}`, "KeepDictionaryZeroValues"},
		{`{"keys":{"id-1":"one","id-01":"other"}}`, "same dictionary key"},
		{`{"zeta":9223372036854775808}`, "cannot unmarshal"},
		{`{"timestamp":"tomorrow"}`, "timestamp"},
	} {
		t.Run(tt.raw, func(t *testing.T) {
			ed := Encoded(row2.Empty(row2.Compact2)).Edit()
			err := ApplyJSON(ed, model, []byte(tt.raw), ApplyJSONOptions{})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %v, want %q", err, tt.want)
			}
		})
	}
	ed := Encoded(row2.Empty(row2.Compact2)).Edit()
	if err := ApplyJSON(ed, nil, []byte(`{"named":null}`), ApplyJSONOptions{}); err == nil || !strings.Contains(err.Error(), "without a model") {
		t.Fatalf("got %v for named property without model", err)
	}
}

func TestOrderedJSONNativeAndMessagePack(t *testing.T) {
	type child struct {
		Zulu  bool   `kvo:"zulu"`
		Alpha string `kvo:"alpha"`
	}
	type root struct {
		Zeta  string            `kvo:"zeta"`
		Items []*child          `kvo:"items"`
		Dict  map[string]*child `kvo:"dict"`
		Maybe Optional[bool]    `kvo:"maybe"`
		Empty child             `kvo:"empty"`
		Time  time.Time         `kvo:"time"`
	}
	s := NewSchema()
	nested := NewEntityType(s, "nested", reflect.TypeFor[child]())
	NewModel(s, nested, func(b *ModelBuilder) {
		b.Prop(declareJSONTestProp(s, 2, "zulu", TBool))
		b.Prop(declareJSONTestProp(s, 1, "alpha", TMachineString))
	})
	model := NewModel(s, NewEntityType(s, "root", reflect.TypeFor[root]()), func(b *ModelBuilder) {
		b.Prop(declareJSONTestProp(s, 7, "zeta", TMachineString))
		b.Prop(declareJSONTestProp(s, 4, "items", ListOf(nested)))
		b.Prop(declareJSONTestProp(s, 3, "dict", MapOf(TMachineString, nested)))
		b.Prop(declareJSONTestProp(s, 5, "maybe", TBool), PresenceIsSignificant)
		b.Prop(declareJSONTestProp(s, 6, "empty", nested))
		b.Prop(declareJSONTestProp(s, 8, "time", TTimestamp))
	})
	binding := Bind(reflect.TypeFor[root](), model)
	val := root{Zeta: "first", Items: []*child{nil, {Alpha: "A", Zulu: true}},
		Dict: map[string]*child{"z": nil, "a": {Alpha: "B", Zulu: true}}, Maybe: Optional[bool]{Present: true}}
	for _, r := range []Record{binding.Record(reflect.ValueOf(&val)), binding.MessagePack(msgpack.Encode(nil, reflect.ValueOf(&val)))} {
		got := marshalOrdered(t, r, model, JSONOptions{OmitZero: true, IncludeUnknown: true})
		want := `{"zeta":"first","items":[null,{"zulu":true,"alpha":"A"}],"dict":{"a":{"zulu":true,"alpha":"B"},"z":null},"maybe":false}`
		if got != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	}
}

func TestApplyJSONBoundsNesting(t *testing.T) {
	model := orderedJSONModel()
	for _, tc := range []struct{ name, open, close string }{
		{"array", "[", "]"},
		{"object", `{"a":`, "}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := func(depth int) string {
				empty := tc.open[:1] + tc.close
				return `{"extra":` + strings.Repeat(tc.open, depth-2) + empty + strings.Repeat(tc.close, depth-2) + "}"
			}
			ed := Encoded(row2.Empty(row2.Compact2)).Edit()
			applyTestJSON(t, ed, model, input(maxJSONDepth), ApplyJSONOptions{})
			err := ApplyJSON(ed, model, []byte(input(maxJSONDepth+1)), ApplyJSONOptions{})
			if err == nil || !strings.Contains(err.Error(), "JSON nesting exceeds 128") {
				t.Fatalf("got %v for excessive JSON nesting", err)
			}
		})
	}
}

func TestApplyJSONRepairsNaN(t *testing.T) {
	model := orderedJSONModel()
	ed := Encoded(row2.Empty(row2.Compact2)).WithModel(model).Edit()
	ed.SetValue(18, values.Float32(float32(math.NaN())))
	r := ed.Record()
	if !math.IsNaN(float64(r.GetValue(18).AsFloat32())) {
		t.Fatal("test row must store NaN")
	}
	ed = r.Edit()
	applyTestJSON(t, ed, model, `{"ratio":1.5}`, ApplyJSONOptions{Current: r})
	if got := ed.Record().GetValue(18).AsFloat32(); got != 1.5 {
		t.Fatalf("got %v, want 1.5", got)
	}
}

type panickingJSONEnum uint64

func (v panickingJSONEnum) MarshalJSON() ([]byte, error) {
	if v > 1 {
		panic("invalid enum value")
	}
	return json.Marshal(uint64(v))
}

func TestApplyJSONRepairsValueWhoseMarshalerPanics(t *testing.T) {
	s := NewSchema()
	typ := NewScalarSubtype[panickingJSONEnum]("enum", TUint64)
	model := NewModel(s, NewEntityType(s, "root"), func(b *ModelBuilder) {
		b.Prop(declareJSONTestProp(s, 1, "enum", typ))
	})
	ed := Encoded(row2.Empty(row2.Compact2)).WithModel(model).Edit()
	ed.SetValue(1, values.Uint(2))
	record := ed.Record()
	ed = record.Edit()
	opts := ApplyJSONOptions{Current: record}
	err := ApplyJSON(ed, model, []byte(`{"enum":"invalid"}`), opts)
	if err == nil || !strings.Contains(err.Error(), "cannot unmarshal") {
		t.Fatalf("replacement should report its validation error, got %v", err)
	}
	applyTestJSON(t, ed, model, `{"enum":1}`, opts)
	if got := marshalOrdered(t, ed.Record(), model, JSONOptions{}); got != `{"enum":1}` {
		t.Fatalf("got %s after replacing invalid enum", got)
	}
}

func TestApplyJSONBatchesRawChangesInSharedEditor(t *testing.T) {
	var w row2.Writer
	w.Begin(0, "", row2.Object, row2.Compact2)
	w.Put(1, "", values.Uint(42), row2.Word)
	w.Put(2, "", values.Bytes([]byte{255}), row2.Data)
	w.PutPresent(3, "", values.Value{}, row2.Word)
	w.Finish(true)
	wire := row2.Edit(row2.Open(w.BytesWritten()))
	ed := EditEncoded(wire)
	applyTestJSON(t, ed, nil, `{"#1":null,"#2":"/w==","#3":null}`, ApplyJSONOptions{})
	r := Encoded(wire.Snapshot())
	if got := marshalOrdered(t, r, nil, JSONOptions{IncludeUnknown: true}); got != `{"#2":"/w=="}` {
		t.Fatalf("got %s for shared editor", got)
	}
}

type collidingJSONMapKey uint64

func (k collidingJSONMapKey) MarshalText() ([]byte, error) { return []byte("same"), nil }

func TestJSONRejectsDuplicateProjectedMapKeys(t *testing.T) {
	type row struct {
		Dict map[collidingJSONMapKey]string `kvo:"dict"`
	}
	s := NewSchema()
	key := NewIntType("key", func(_ *FmtContext, _ collidingJSONMapKey) string { return "same" })
	model := NewModel(s, NewEntityType(s, "row", reflect.TypeFor[row]()), func(b *ModelBuilder) {
		b.Prop(declareJSONTestProp(s, 1, "dict", MapOf(key, TMachineString)))
	})
	binding := Bind(reflect.TypeFor[row](), model)
	v := reflect.ValueOf(&row{Dict: map[collidingJSONMapKey]string{1: "first", 2: "second"}})
	compact := row2.Open(binding.Encode(nil, v.Elem(), row2.Compact2))
	fast := row2.Open(binding.Encode(nil, v.Elem(), row2.Fast2))
	// Write raw numeric MessagePack keys so the fixture reaches the JSON codec.
	msgRow := struct{ Dict map[uint64]string }{map[uint64]string{1: "first", 2: "second"}}
	for _, tc := range []struct {
		name string
		r    Record
	}{
		{"native", binding.Record(v)},
		{"MessagePack", binding.MessagePack(msgpack.Encode(nil, reflect.ValueOf(&msgRow)))},
		{"Compact2", binding.Encoded(compact)},
		{"Fast2", binding.Encoded(fast)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			legacy, err := tc.r.TryToJSON(model, JSONOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if dict := legacy["dict"].(map[string]any); len(dict) != 1 || dict["same"] == nil {
				t.Fatalf("legacy projection got %v for colliding map keys", dict)
			}
			if _, err := tc.r.TryToOrderedJSON(model, JSONOptions{}); err == nil || !strings.Contains(err.Error(), `duplicate projected JSON map key "same"`) {
				t.Fatalf("ordered projection got %v for colliding map keys", err)
			}
		})
	}
}
