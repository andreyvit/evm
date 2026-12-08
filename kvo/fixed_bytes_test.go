package kvo_test

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/andreyvit/evm/kvo"
	"github.com/andreyvit/evm/kvo/codec/row2"
	"github.com/vmihailenco/msgpack/v5"
)

type fixedHash32 [32]byte

func (h fixedHash32) EncodeMsgpack(enc *msgpack.Encoder) error {
	return enc.EncodeBytes(h[:])
}

func (h *fixedHash32) DecodeMsgpack(dec *msgpack.Decoder) error {
	raw, err := dec.DecodeBytes()
	if err != nil {
		return err
	}
	if len(raw) == 0 {
		*h = fixedHash32{}
		return nil
	}
	copy(h[:], raw)
	return nil
}

type fixedBytesRecord struct {
	ID   uint64      `msgpack:"id" kvo:"id"`
	Hash fixedHash32 `msgpack:"h,omitempty" kvo:"hash"`
}

func TestFixedByteArrayBinding(t *testing.T) {
	s := kvo.NewSchema()
	kID := kvo.NewUnsignedProp[uint64](s, 1, "id", kvo.TUint64)
	kHash := kvo.NewBytesProp[[]byte](s, 2, "hash", kvo.TBytes)
	m := kvo.NewModel(s, kvo.NewEntityType(s, "FixedBytes"), func(b *kvo.ModelBuilder) {
		b.Prop(kID, kvo.PrimaryKey)
		b.Prop(kHash)
	})
	m.RegisterNativeType(reflect.TypeFor[fixedBytesRecord]())
	binding := kvo.Bind(reflect.TypeFor[fixedBytesRecord](), m)

	var wantHash fixedHash32
	for i := range wantHash {
		wantHash[i] = byte(i + 1)
	}
	in := fixedBytesRecord{ID: 7, Hash: wantHash}

	// Compact2 & Fast2 roundtrip
	for _, layout := range []row2.Layout{row2.Compact2, row2.Fast2} {
		raw := binding.Encode(nil, reflect.ValueOf(in), layout)
		var out fixedBytesRecord
		if err := binding.TryDecode(raw, reflect.ValueOf(&out).Elem()); err != nil {
			t.Fatalf("TryDecode(%v) failed: %v", layout, err)
		}
		if out != in {
			t.Fatalf("roundtrip mismatch (%v): got %+v want %+v", layout, out, in)
		}
		rec := binding.Encoded(row2.Trusted(raw))
		if !rec.Has(kHash.Code()) {
			t.Fatalf("expected Has(hash)=true (%v)", layout)
		}
		if got := kHash.Get(rec); !bytes.Equal(got, wantHash[:]) {
			t.Fatalf("Get(hash) mismatch (%v): got %x want %x", layout, got, wantHash[:])
		}
	}

	// Zero fixed byte array omits property
	zeroIn := fixedBytesRecord{ID: 9}
	zeroRaw := binding.Encode(nil, reflect.ValueOf(zeroIn), row2.Compact2)
	if binding.Encoded(row2.Trusted(zeroRaw)).Has(kHash.Code()) {
		t.Fatalf("expected Has(hash)=false for zero array")
	}
	var zeroOut fixedBytesRecord
	if err := binding.TryDecode(zeroRaw, reflect.ValueOf(&zeroOut).Elem()); err != nil {
		t.Fatalf("TryDecode zero failed: %v", err)
	}
	if zeroOut != zeroIn {
		t.Fatalf("zero roundtrip mismatch: got %+v want %+v", zeroOut, zeroIn)
	}

	// Native view + edit
	nativeRec := binding.Record(reflect.ValueOf(&in))
	if !nativeRec.Has(kHash.Code()) || !bytes.Equal(kHash.Get(nativeRec), wantHash[:]) {
		t.Fatalf("Native view mismatch")
	}
	var updatedHash fixedHash32
	updatedHash[0] = 0xAB
	updatedHash[31] = 0xCD
	ed := binding.Encoded(row2.Trusted(binding.Encode(nil, reflect.ValueOf(in), row2.Compact2))).Edit()
	kHash.Set(ed, updatedHash[:])
	var editedOut fixedBytesRecord
	if err := binding.TryDecode(ed.Snapshot().Raw(), reflect.ValueOf(&editedOut).Elem()); err != nil {
		t.Fatalf("TryDecode edited failed: %v", err)
	}
	if editedOut.Hash != updatedHash {
		t.Fatalf("edited hash mismatch: got %x want %x", editedOut.Hash, updatedHash)
	}

	// Invalid length must fail validation
	badEd := binding.Encoded(row2.Trusted(binding.Encode(nil, reflect.ValueOf(in), row2.Compact2))).Edit()
	kHash.Set(badEd, []byte{1, 2, 3})
	var badOut fixedBytesRecord
	if err := binding.TryDecode(badEd.Snapshot().Raw(), reflect.ValueOf(&badOut).Elem()); err == nil {
		t.Fatalf("expected error decoding 3-byte slice into [32]byte")
	}

	// MessagePack roundtrip
	mpRaw, err := msgpack.Marshal(&in)
	if err != nil {
		t.Fatalf("msgpack.Marshal failed: %v", err)
	}
	mpRec := binding.MessagePack(mpRaw)
	if !mpRec.Has(kHash.Code()) || !bytes.Equal(kHash.Get(mpRec), wantHash[:]) {
		t.Fatalf("MessagePack view mismatch: has=%v got=%x", mpRec.Has(kHash.Code()), kHash.Get(mpRec))
	}
	var fromMP fixedBytesRecord
	if err := binding.TryDecodeRecord(mpRec, reflect.ValueOf(&fromMP).Elem()); err != nil {
		t.Fatalf("TryDecodeRecord(MessagePack) failed: %v", err)
	}
	if fromMP != in {
		t.Fatalf("MessagePack roundtrip mismatch: got %+v want %+v", fromMP, in)
	}

	// Code generation succeeds cleanly
	if _, err := binding.TryGenerate("gen", "FixedBytes"); err != nil {
		t.Fatalf("TryGenerate failed: %v", err)
	}
}
