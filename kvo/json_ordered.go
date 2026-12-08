package kvo

import (
	"bytes"
	"context"
	"encoding"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"

	"github.com/andreyvit/evm/kvo/codec/row2"
	"github.com/andreyvit/evm/values"
)

// OrderedField is a named JSON object member.
type OrderedField struct {
	Name  string
	Value any
}

// OrderedObject marshals its members in slice order. An empty object marshals as {}.
type OrderedObject []OrderedField

func (obj OrderedObject) MarshalJSON() ([]byte, error) {
	out := []byte{'{'}
	for i, f := range obj {
		if i != 0 {
			out = append(out, ',')
		}
		name, _ := json.Marshal(f.Name)
		out = append(out, name...)
		out = append(out, ':')
		v, err := json.Marshal(f.Value)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name, err)
		}
		out = append(out, v...)
	}
	return append(out, '}'), nil
}

// TryToOrderedJSON renders modeled fields in declaration order. A nil model
// requires IncludeUnknown and projects only the raw fields of a packed record.
func (r Record) TryToOrderedJSON(model *Model, options JSONOptions) (out OrderedObject, err error) {
	defer func() {
		if p := recover(); p != nil {
			out = nil
			err = recoveredError("record ordered JSON", p)
		}
	}()
	if model == nil && !options.IncludeUnknown {
		return nil, fmt.Errorf("ordered JSON requires a model or IncludeUnknown")
	}
	return jsonOrderedObject(r.expanded(), model, orderedProjection(options), 0)
}

func orderedProjection(options JSONOptions) jsonProjection {
	if options.Context == nil {
		options.Context = context.Background()
	}
	return jsonProjection{JSONOptions: options, ordered: true}
}

func jsonRecordData(r recordView, model *Model, o jsonProjection, depth int) (any, error) {
	if o.ordered {
		return jsonOrderedObject(r, model, o, depth)
	}
	return jsonObject(r, model, o, depth)
}

func jsonOrderedObject(r recordView, model *Model, o jsonProjection, depth int) (OrderedObject, error) {
	var props []*PropInstance
	if model != nil {
		props = model.props
	}
	if err := jsonCheck(o, 64+uint64(len(props))*128, depth); err != nil {
		return nil, err
	}
	if r.Missing() {
		return nil, nil
	}
	out := make(OrderedObject, 0, len(props))
	for _, pi := range props {
		prop := pi.Prop
		if !o.IncludeUnexposedToEVMGuests && !model.IsExposedToEVMGuests(prop.Code()) {
			continue
		}
		significant := pi.Flags&PresenceIsSignificant != 0
		if significant && !r.Has(prop.Code()) {
			if !o.OmitZero {
				out = append(out, OrderedField{prop.Name(), nil})
			}
			continue
		}
		value, err := jsonOrderedProperty(r, pi, o, depth+1)
		if err != nil {
			return nil, fmt.Errorf("%s.%s: %w", model.Name(), prop.Name(), err)
		}
		if !o.OmitZero || significant || !jsonZero(value) {
			out = append(out, OrderedField{prop.Name(), value})
		}
	}
	if o.IncludeUnknown {
		wire := packedJSONView(r)
		for it := wire.Iter(); ; {
			key, _, cell, ok := it.Next()
			if !ok {
				break
			}
			if model != nil && model.PropByCode(key) != nil {
				continue
			}
			word, payload := cell.Raw()
			if err := jsonCheck(o, 64+uint64(len(payload)), depth); err != nil {
				return nil, err
			}
			out = append(out, OrderedField{"#" + strconv.FormatUint(key, 10), rawJSONValue(word, payload)})
		}
	}
	return out, nil
}

func jsonOrderedProperty(r recordView, pi *PropInstance, o jsonProjection, depth int) (any, error) {
	key, typ := pi.Prop.Code(), pi.Prop.AnyType()
	if child := typ.Model(); child != nil {
		row := r.Child(row2.Step{Key: key, Options: WriteOptions(pi.Flags)})
		if row.Missing() {
			return nil, nil
		}
		return jsonOrderedObject(row, child, o, depth)
	}
	switch typ.(type) {
	case *ListType, *MapType:
		return jsonCollectionField(r, key, typ, o, depth)
	default:
		return jsonPresentData(r.GetAs(key, Encoding(typ)), typ, o, depth, pi.Flags&PresenceIsSignificant != 0)
	}
}

func packedJSONView(r recordView) row2.View {
	if r.memory != nil {
		return r.memory.snapshot()
	}
	return r.wire
}

// Inline words (including an explicit zero) are JSON numbers. Payloads are
// base64 strings, via encoding/json's []byte codec.
func rawJSONValue(word uint64, payload []byte) any {
	if payload == nil {
		return word
	}
	return bytes.Clone(payload)
}

func jsonZero(v any) bool {
	switch v := v.(type) {
	case nil:
		return true
	case interface{ IsValid() bool }:
		return !v.IsValid()
	case interface{ IsZero() bool }:
		return v.IsZero()
	case json.Number:
		digits, _ := jsonNumberParts(v.String())
		return digits == ""
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Map, reflect.Slice:
		return rv.Len() == 0
	default:
		return rv.IsZero()
	}
}

func jsonProjectedMapKey(v values.Value, typ AnyType, o jsonProjection, depth int) (string, error) {
	if !o.ordered {
		return jsonMapKey(v, typ), nil
	}
	if typ.ValueKind() == ValueKindScalarData {
		return string(v.AsBytes()), nil
	}
	key, err := jsonData(v, typ, o, depth)
	if err != nil {
		return "", err
	}
	if key, ok := key.(encoding.TextMarshaler); ok {
		text, err := key.MarshalText()
		return string(text), err
	}
	raw, err := json.Marshal(key)
	if err != nil {
		return "", err
	}
	if raw[0] == '"' {
		var text string
		err := json.Unmarshal(raw, &text)
		return text, err
	}
	return string(raw), nil
}
