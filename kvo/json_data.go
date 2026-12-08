package kvo

import (
	"context"
	"fmt"
	"reflect"
	"time"

	"github.com/andreyvit/evm/kvo/codec/row2"
	"github.com/andreyvit/evm/values"
)

// JSONOptions lets a host meter a detached JSON projection.
type JSONOptions struct {
	Context context.Context
	Charge  func(uint64) error
	// IncludeUnexposedToEVMGuests includes properties marked DoNotExposeToEVMGuests
	// (and properties referencing models marked DoNotExposeToEVMGuests).
	// Default false omits them (fail-closed for guest-facing JSON).
	IncludeUnexposedToEVMGuests bool
	// OmitZero skips zero-valued fields in the ordered projection.
	OmitZero bool
	// IncludeUnknown appends raw packed fields to the ordered projection.
	IncludeUnknown bool
}

type jsonProjection struct {
	JSONOptions
	ordered bool
}

// ToJSON copies schema properties into JSON data, retaining native scalar codecs.
// The returned map and its children do not borrow the record's storage.
func (r recordView) ToJSON(model *Model, options JSONOptions) (map[string]any, error) {
	if r.Missing() {
		return nil, nil
	}
	if options.Context == nil {
		options.Context = context.Background()
	}
	return jsonObject(r, model, jsonProjection{JSONOptions: options}, 0)
}

const maxJSONDepth = 128

func jsonCheck(o jsonProjection, n uint64, depth int) error {
	if depth > maxJSONDepth {
		return fmt.Errorf("JSON nesting exceeds %d", maxJSONDepth)
	}
	if err := o.Context.Err(); err != nil {
		return err
	}
	if o.Charge != nil {
		return o.Charge(n)
	}
	return nil
}
func jsonObject(r recordView, model *Model, o jsonProjection, depth int) (map[string]any, error) {
	props := model.AllProps()
	count := len(props)
	if !o.IncludeUnexposedToEVMGuests {
		count = 0
		for _, prop := range props {
			if model.IsExposedToEVMGuests(prop.Code()) {
				count++
			}
		}
	}
	if err := jsonCheck(o, 64+uint64(count)*128, depth); err != nil {
		return nil, err
	}
	out := make(map[string]any, count)
	for _, prop := range props {
		if !o.IncludeUnexposedToEVMGuests && !model.IsExposedToEVMGuests(prop.Code()) {
			continue
		}
		var v any
		var err error
		if child := prop.AnyType().Model(); child != nil {
			row := r.Child(row2.Step{Key: prop.Code()})
			if !row.Missing() {
				v, err = jsonObject(row, child, o, depth+1)
			}
		} else {
			switch prop.AnyType().(type) {
			case *ListType, *MapType:
				v, err = jsonCollectionField(r, prop.Code(), prop.AnyType(), o, depth+1)
			default:
				v, err = jsonData(r.GetAs(prop.Code(), Encoding(prop.AnyType())), prop.AnyType(), o, depth+1)
			}
		}
		if err != nil {
			return nil, fmt.Errorf("%s.%s: %w", model.Name(), prop.Name(), err)
		}
		out[prop.Name()] = v
	}
	return out, nil
}
func jsonData(v values.Value, typ AnyType, o jsonProjection, depth int) (any, error) {
	return jsonPresentData(v, typ, o, depth, false)
}

// Empty encoded containers have no payload; their parent carries presence.
func jsonPresentData(v values.Value, typ AnyType, o jsonProjection, depth int, present bool) (any, error) {
	if err := jsonCheck(o, row2.PayloadSize(v)+32, depth); err != nil {
		return nil, err
	}
	if model := typ.Model(); model != nil {
		if row2.Trusted(v.AsBytes()).Missing() && !present {
			return nil, nil
		}
		return jsonRecordData(encodedView(row2.Trusted(v.AsBytes())).WithModel(model), model, o, depth+1)
	}
	switch typ := typ.(type) {
	case *JSONType:
		if err := jsonCheck(o, uint64(len(v.AsBytes()))*8, depth); err != nil {
			return nil, err
		}
		if o.ordered {
			return decodeJSONData(v.AsBytes())
		}
		var out any
		DecodeJSON(v, &out)
		return out, nil
	case *WordType:
		t := typ.NativeType()
		if t == reflect.TypeFor[time.Time]() {
			t := Uint64ToTime(v.AsUint())
			if o.ordered {
				t = t.UTC()
			}
			return t, nil
		}
		out := reflect.New(t).Elem()
		switch t.Kind() {
		case reflect.Bool:
			out.SetBool(v.AsUint() != 0)
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			out.SetInt(v.AsInt())
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			out.SetUint(v.AsUint())
		case reflect.Float32:
			out.SetFloat(float64(v.AsFloat32()))
		case reflect.Float64:
			out.SetFloat(v.AsFloat())
		default:
			return nil, fmt.Errorf("unsupported scalar %s", typ.Name())
		}
		return out.Interface(), nil
	case *ScalarDataType:
		if typ == TTimestamp {
			return v.AsTime(), nil
		}
		t := typ.NativeType()
		if t.Kind() == reflect.String {
			text := string(v.AsBytes())
			if o.ordered {
				return reflect.ValueOf(text).Convert(t).Interface(), nil
			}
			return text, nil
		}
		data := append([]byte(nil), v.AsBytes()...)
		if o.ordered {
			if present && data == nil {
				data = []byte{}
			}
			return reflect.ValueOf(data).Convert(t).Interface(), nil
		}
		return data, nil
	case *ListType:
		view := row2.Trusted(v.AsBytes())
		if view.Missing() && !present {
			return nil, nil
		}
		if err := jsonCheck(o, uint64(view.Len())*16, depth); err != nil {
			return nil, err
		}
		out := make([]any, 0, view.Len())
		it := view.Iter()
		for {
			_, _, cell, ok := it.Next()
			if !ok {
				break
			}
			item, err := jsonPresentData(cell.Decode(Encoding(typ.ItemType())), typ.ItemType(), o, depth+1, true)
			if err != nil {
				return nil, err
			}
			out = append(out, item)
		}
		return out, nil
	case *MapType:
		view := row2.Trusted(v.AsBytes())
		if view.Missing() && !present {
			return nil, nil
		}
		if err := jsonCheck(o, uint64(view.Len())*128, depth); err != nil {
			return nil, err
		}
		out := make(map[string]any, view.Len())
		it := view.Iter()
		for {
			key, text, cell, ok := it.Next()
			if !ok {
				break
			}
			name := string(text)
			if view.Kind() != row2.Dictionary {
				var err error
				name, err = jsonProjectedMapKey(values.Uint(key), typ.MapKeyType(), o, depth+1)
				if err != nil {
					return nil, err
				}
			}
			item, err := jsonPresentData(cell.Decode(Encoding(typ.ItemType())), typ.ItemType(), o, depth+1, true)
			if err != nil {
				return nil, err
			}
			if err := addJSONMapEntry(out, name, item, o.ordered); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	return nil, fmt.Errorf("unsupported JSON type %s", typ.Name())
}
