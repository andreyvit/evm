package row2

import (
	"bytes"
	"math"
	"testing"

	"github.com/andreyvit/evm/values"
)

func TestFieldRaw(t *testing.T) {
	for _, layout := range []Layout{Compact2, Fast2} {
		t.Run(layout.String(), func(t *testing.T) {
			payload := []byte{0, 255, 42}
			var w Writer
			w.Begin(0, "", Object, layout)
			w.Put(1, "", values.Uint(123), Word)
			w.PutPresent(2, "", values.Value{}, Word)
			w.Put(3, "", values.Bytes(payload), Data)
			w.Put(4, "", values.Uint(math.MaxUint64), Word)
			w.Finish(true)
			r := Open(w.BytesWritten())

			if word, raw := r.RawField(1).Raw(); word != 123 || raw != nil {
				t.Fatalf("inline field = %d, %x", word, raw)
			}
			if word, raw := r.RawField(2).Raw(); word != 0 || raw != nil || !r.Has(2) || r.Has(5) {
				t.Fatalf("explicit zero = %d, %x", word, raw)
			}
			if word, raw := r.RawField(3).Raw(); word != 0 || !bytes.Equal(raw, payload) {
				t.Fatalf("payload field = %d, %x", word, raw)
			}
			word, raw := r.RawField(4).Raw()
			if layout == Fast2 && (word != math.MaxUint64 || raw != nil) {
				t.Fatalf("wide Fast2 word = %d, %x", word, raw)
			}
			if layout == Compact2 && (word != 0 || !bytes.Equal(raw, bytes.Repeat([]byte{0xff}, 8))) {
				t.Fatalf("wide Compact2 raw bytes = %d, %x", word, raw)
			}
		})
	}
}
