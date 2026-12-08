package kvo

import (
	"encoding"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/andreyvit/evm/kvo/codec/row2"
	"github.com/andreyvit/evm/values"
)

// ApplyJSONOptions controls property lookup and unchanged-value detection.
type ApplyJSONOptions struct {
	IncludeUnexposedToEVMGuests bool
	IgnoreMetadataPrefix        string
	Current                     Record
}

// ApplyJSON patches an editor with a JSON object. Save the edit only after a
// successful call. Omitted fields stay unchanged and nested objects merge.
func ApplyJSON(ed *Editor, model *Model, raw []byte, opts ApplyJSONOptions) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = recoveredError("record JSON patch", p)
		}
	}()
	object, err := decodeJSONPatch(raw)
	if err != nil {
		return err
	}
	if model != nil {
		ed.WithModel(model)
	}
	if err := applyJSONObject(ed, model, object, opts.Current.expanded(), opts); err != nil {
		return err
	}
	if ed.packedMode == sharedPackedEdit {
		ed.flush()
	}
	return nil
}

func applyJSONObject(ed *Editor, model *Model, object map[string]any, current recordView, opts ApplyJSONOptions) error {
	seen := make(map[uint64]string)
	o := orderedProjection(JSONOptions{
		IncludeUnexposedToEVMGuests: opts.IncludeUnexposedToEVMGuests,
		IncludeUnknown:              true,
	})
	names := slices.Sorted(maps.Keys(object))
	raw := current.wire
	if ed.wire != nil && raw.Missing() && slices.ContainsFunc(names, func(name string) bool {
		return strings.HasPrefix(name, "#")
	}) {
		raw = ed.Snapshot()
	}
	for _, name := range names {
		if opts.IgnoreMetadataPrefix != "" && strings.HasPrefix(name, opts.IgnoreMetadataPrefix) {
			continue
		}
		input := object[name]
		if strings.HasPrefix(name, "#") {
			if err := applyRawJSONProperty(ed, model, raw, seen, name, input); err != nil {
				return err
			}
			continue
		}
		if model == nil {
			return fmt.Errorf("cannot write property %q without a model", name)
		}
		pi := model.propsByName[name]
		if pi == nil || !opts.IncludeUnexposedToEVMGuests && !model.IsExposedToEVMGuests(pi.Prop.Code()) {
			return fmt.Errorf("unknown property %q in %s", name, model.Name())
		}
		key := pi.Prop.Code()
		if previous, ok := seen[key]; ok {
			return fmt.Errorf("properties %q and %q both refer to %s.%s", previous, name, model.Name(), pi.Prop.Name())
		}
		seen[key] = name
		if err := applyJSONProperty(ed, pi, input, current, opts, o); err != nil {
			return fmt.Errorf("%s.%s: %w", model.Name(), pi.Prop.Name(), err)
		}
	}
	return nil
}

func applyRawJSONProperty(ed *Editor, model *Model, raw row2.View, seen map[uint64]string, name string, input any) error {
	key, err := strconv.ParseUint(name[1:], 10, 64)
	if err != nil {
		return fmt.Errorf("invalid raw property %q: expected # followed by a decimal property code", name)
	}
	if model != nil && model.PropByCode(key) != nil {
		return fmt.Errorf("raw property %s is declared in model %s", name, model.Name())
	}
	if previous, ok := seen[key]; ok {
		return fmt.Errorf("raw properties %q and %q both refer to #%d", previous, name, key)
	}
	seen[key] = name
	if input == nil {
		if ed.wire == nil {
			return fmt.Errorf("cannot delete raw property %s without a packed editor", name)
		}
		if raw.Has(key) {
			// Stage the deletion without decoding the field or rebuilding the row.
			ed.stage(editField{step: row2.Step{Key: key}})
		}
		return nil
	}
	if ed.wire != nil && raw.Has(key) {
		word, payload := raw.RawField(key).Raw()
		same, err := matchesJSON(input, rawJSONValue(word, payload))
		if err != nil || same {
			return err
		}
	}
	return fmt.Errorf("cannot write untyped value to unknown property #%d; set to null to delete", key)
}

func applyJSONProperty(ed *Editor, pi *PropInstance, input any, current recordView, opts ApplyJSONOptions, o jsonProjection) error {
	prop := pi.Prop
	key, typ := prop.Code(), prop.AnyType()
	step := row2.Step{Key: key, Options: WriteOptions(pi.Flags)}
	significant := pi.Flags&PresenceIsSignificant != 0
	if input == nil && (significant || !jsonScalarAcceptsNull(typ)) {
		ed.Delete(prop)
		return nil
	}
	if model := typ.Model(); model != nil {
		object, ok := input.(map[string]any)
		if !ok {
			return fmt.Errorf("expected a JSON object")
		}
		child := ed.editChild(key)
		if child == nil {
			child = ed.newChild(key)
		}
		return applyJSONObject(child, model, object, current.Child(step), opts)
	}
	if input != nil && !current.Missing() && (!significant || current.Has(key)) &&
		matchesCurrentJSONProperty(input, current, pi, o) {
		return nil
	}
	layout := row2.Fast2
	if step.Options&row2.Compact != 0 || ed.wire != nil && ed.wire.Snapshot().Layout() == row2.Compact2 {
		layout = row2.Compact2
	}
	v, err := encodeJSONProperty(input, typ, pi.Flags, layout, opts)
	if err != nil {
		return err
	}
	return ed.TryFastSetPathValue([]row2.Step{step}, v)
}

// The old value may be unrepresentable (for example, NaN). In that case the
// incoming value still gets its normal chance to replace it.
func matchesCurrentJSONProperty(input any, current recordView, pi *PropInstance, o jsonProjection) (matches bool) {
	defer func() {
		if recover() != nil {
			matches = false
		}
	}()
	rendered, err := jsonOrderedProperty(current, pi, o, 1)
	if err != nil {
		return false
	}
	same, err := matchesJSON(input, rendered)
	if err != nil || same {
		return same
	}
	// A list or map of records can come from either display mode.
	for item := pi.Prop.AnyType().ItemType(); item != nil; item = item.ItemType() {
		if item.Model() != nil {
			o.OmitZero = true
			rendered, err := jsonOrderedProperty(current, pi, o, 1)
			if err != nil {
				return false
			}
			same, _ := matchesJSON(input, rendered)
			return same
		}
	}
	return false
}

func jsonScalarType(typ AnyType) reflect.Type {
	switch t := typ.(type) {
	case *WordType:
		return t.NativeType()
	case *ScalarDataType:
		return t.NativeType()
	default:
		return nil
	}
}

func jsonScalarAcceptsNull(typ AnyType) bool {
	t := jsonScalarType(typ)
	return t != nil && reflect.PointerTo(t).Implements(reflect.TypeFor[json.Unmarshaler]())
}

func encodeJSONProperty(input any, typ AnyType, flags PropFlag, layout row2.Layout, opts ApplyJSONOptions) (values.Value, error) {
	if model := typ.Model(); model != nil {
		object, ok := input.(map[string]any)
		if !ok {
			return values.Value{}, fmt.Errorf("expected a JSON object")
		}
		ed := Encoded(row2.Empty(layout)).WithModel(model).Edit()
		if err := applyJSONObject(ed, model, object, recordView{}, opts); err != nil {
			return values.Value{}, err
		}
		return values.Bytes(ed.Snapshot().Raw()), nil
	}
	switch t := typ.(type) {
	case *ListType:
		list, ok := input.([]any)
		if !ok {
			return values.Value{}, fmt.Errorf("expected a JSON array")
		}
		w := row2.AcquireWriter(nil)
		defer w.Release()
		w.Begin(0, "", row2.List, layout)
		for i, item := range list {
			v, err := encodeJSONProperty(item, t.ItemType(), 0, layout, opts)
			if err != nil {
				return values.Value{}, fmt.Errorf("item %d: %w", i, err)
			}
			w.PutPresent(0, "", v, Encoding(t.ItemType()))
		}
		w.Finish(true)
		return values.Bytes(w.BytesWritten()), nil
	case *MapType:
		object, ok := input.(map[string]any)
		if !ok {
			return values.Value{}, fmt.Errorf("expected a JSON object")
		}
		return encodeJSONMap(object, t, flags, layout, opts)
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return values.Value{}, err
	}
	if _, ok := typ.(*JSONType); ok {
		return values.Bytes(raw), nil
	}
	native := jsonScalarType(typ)
	if native == nil {
		return values.Value{}, fmt.Errorf("unsupported JSON type %s", typ.Name())
	}
	if input == nil && !jsonScalarAcceptsNull(typ) {
		return values.Value{}, fmt.Errorf("null is not a %s", typ.Name())
	}
	dst := reflect.New(native)
	if err := json.Unmarshal(raw, dst.Interface()); err != nil {
		return values.Value{}, err
	}
	return packJSONScalar(dst.Elem(), typ)
}

func packJSONScalar(v reflect.Value, typ AnyType) (values.Value, error) {
	if v.Type() == reflect.TypeFor[time.Time]() {
		t := v.Interface().(time.Time)
		if typ == TTimestamp {
			return values.Time(t), nil
		}
		return Timestamp(t), nil
	}
	switch v.Kind() {
	case reflect.Bool:
		if v.Bool() {
			return values.Uint(1), nil
		}
		return values.Value{}, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return values.Int(v.Int()), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return values.Uint(v.Uint()), nil
	case reflect.Float32:
		return values.Float32(float32(v.Float())), nil
	case reflect.Float64:
		return values.Float(v.Float()), nil
	case reflect.String:
		return values.String(v.String()), nil
	case reflect.Slice:
		return values.Bytes(v.Bytes()), nil
	default:
		return values.Value{}, fmt.Errorf("unsupported JSON scalar %s", v.Type())
	}
}

func encodeJSONMap(object map[string]any, typ *MapType, flags PropFlag, layout row2.Layout, opts ApplyJSONOptions) (values.Value, error) {
	w := row2.AcquireWriter(nil)
	defer w.Release()
	if typ.MapKeyType().ValueKind() == ValueKindScalarData {
		w.Begin(0, "", row2.Dictionary, layout)
		for _, name := range slices.Sorted(maps.Keys(object)) {
			if err := putJSONMapItem(w, 0, name, object[name], typ.ItemType(), flags, layout, opts); err != nil {
				return values.Value{}, err
			}
		}
	} else {
		keys := make(map[uint64]string, len(object))
		for name := range object {
			key, err := decodeJSONMapKey(name, typ.MapKeyType())
			if err != nil {
				return values.Value{}, fmt.Errorf("key %q: %w", name, err)
			}
			if other, ok := keys[key]; ok {
				return values.Value{}, fmt.Errorf("keys %q and %q decode to the same dictionary key", other, name)
			}
			keys[key] = name
		}
		w.Begin(0, "", row2.Object, layout)
		for _, key := range slices.Sorted(maps.Keys(keys)) {
			name := keys[key]
			if err := putJSONMapItem(w, key, "", object[name], typ.ItemType(), flags, layout, opts); err != nil {
				return values.Value{}, fmt.Errorf("key %q: %w", name, err)
			}
		}
	}
	w.Finish(true)
	return values.Bytes(w.BytesWritten()), nil
}

func putJSONMapItem(w *row2.Writer, key uint64, name string, input any, typ AnyType, flags PropFlag, layout row2.Layout, opts ApplyJSONOptions) error {
	v, err := encodeJSONProperty(input, typ, 0, layout, opts)
	if err != nil {
		return fmt.Errorf("entry: %w", err)
	}
	if v.R == 0 && flags&KeepDictionaryZeroValues == 0 {
		return ErrOmittedEntry
	}
	w.PutPresent(key, name, v, Encoding(typ))
	return nil
}

func decodeJSONMapKey(name string, typ AnyType) (uint64, error) {
	t := jsonScalarType(typ)
	if t == nil {
		return 0, fmt.Errorf("unsupported dictionary key type %s", typ.Name())
	}
	dst := reflect.New(t)
	switch key := dst.Interface().(type) {
	case encoding.TextUnmarshaler:
		if err := key.UnmarshalText([]byte(name)); err != nil {
			return 0, err
		}
	case json.Unmarshaler:
		quoted, _ := json.Marshal(name)
		if err := json.Unmarshal(quoted, key); err != nil {
			dst.Elem().SetZero()
			if !json.Valid([]byte(name)) || name == "null" {
				return 0, err
			}
			if err := json.Unmarshal([]byte(name), key); err != nil {
				return 0, err
			}
		}
	default:
		if strings.TrimSpace(name) != name || name == "null" {
			return 0, fmt.Errorf("invalid %s key", typ.Name())
		}
		if err := json.Unmarshal([]byte(name), dst.Interface()); err != nil {
			return 0, err
		}
	}
	v, err := packJSONScalar(dst.Elem(), typ)
	if v.P != nil {
		return 0, fmt.Errorf("%s key does not fit in a word", typ.Name())
	}
	return v.R, err
}
