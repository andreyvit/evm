package kvo

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"strings"
)

func decodeJSONPatch(raw []byte) (map[string]any, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	v, err := readJSONPatchValue(d, 0)
	if err != nil {
		return nil, err
	}
	object, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("expected a JSON object")
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, fmt.Errorf("unexpected data following JSON object")
	}
	return object, nil
}

func readJSONPatchValue(d *json.Decoder, depth int) (any, error) {
	token, err := d.Token()
	if err != nil {
		return nil, err
	}
	if delim, ok := token.(json.Delim); ok && (delim == '{' || delim == '[') && depth >= maxJSONDepth {
		return nil, fmt.Errorf("JSON nesting exceeds %d", maxJSONDepth)
	}
	switch token {
	case json.Delim('{'):
		object := make(map[string]any)
		for d.More() {
			t, err := d.Token()
			if err != nil {
				return nil, err
			}
			name := t.(string)
			if _, exists := object[name]; exists {
				return nil, fmt.Errorf("duplicate JSON object key %q", name)
			}
			v, err := readJSONPatchValue(d, depth+1)
			if err != nil {
				return nil, err
			}
			object[name] = v
		}
		_, err := d.Token()
		return object, err
	case json.Delim('['):
		list := make([]any, 0)
		for d.More() {
			v, err := readJSONPatchValue(d, depth+1)
			if err != nil {
				return nil, err
			}
			list = append(list, v)
		}
		_, err := d.Token()
		return list, err
	default:
		return token, nil
	}
}

func matchesJSON(input any, rendered any) (bool, error) {
	raw, err := json.Marshal(rendered)
	if err != nil {
		return false, err
	}
	current, err := decodeJSONData(raw)
	if err != nil {
		return false, err
	}
	return equalJSONData(input, current), nil
}

func equalJSONData(a, b any) bool {
	switch a := a.(type) {
	case json.Number:
		b, ok := b.(json.Number)
		if !ok {
			return false
		}
		if a == b {
			return true
		}
		ad, ae := jsonNumberParts(a.String())
		bd, be := jsonNumberParts(b.String())
		return ad == bd && (ad == "" || ae.Cmp(&be) == 0)
	case map[string]any:
		b, ok := b.(map[string]any)
		if !ok || len(a) != len(b) {
			return false
		}
		for k, v := range a {
			w, ok := b[k]
			if !ok || !equalJSONData(v, w) {
				return false
			}
		}
		return true
	case []any:
		b, ok := b.([]any)
		if !ok || len(a) != len(b) {
			return false
		}
		for i, v := range a {
			if !equalJSONData(v, b[i]) {
				return false
			}
		}
		return true
	default:
		return a == b
	}
}

// Split a validated JSON number into its signed significant digits and a
// decimal exponent. The exponent can be compared without expanding it.
func jsonNumberParts(s string) (digits string, exp big.Int) {
	digits, e, found := strings.Cut(strings.ToLower(s), "e")
	negative := strings.HasPrefix(digits, "-")
	digits = strings.TrimPrefix(digits, "-")
	whole, frac, _ := strings.Cut(digits, ".")
	digits = strings.TrimLeft(whole+frac, "0")
	if digits == "" {
		return "", exp
	}
	trimmed := strings.TrimRight(digits, "0")
	if found {
		exp.SetString(e, 10)
	}
	exp.Add(&exp, big.NewInt(int64(len(digits)-len(trimmed)-len(frac))))
	if negative {
		trimmed = "-" + trimmed
	}
	return trimmed, exp
}

// decodeJSONData retains the exact decimal JSON numbers for the ordered projection.
func decodeJSONData(raw []byte) (any, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var v any
	err := d.Decode(&v)
	return v, err
}
