package row2_test

import (
	"fmt"

	"github.com/andreyvit/evm/kvo/codec/row2"
	"github.com/andreyvit/evm/values"
)

func ExampleWriter() {
	w := row2.AcquireWriter(nil)
	defer w.Release()
	w.Begin(0, "", row2.Object, row2.Fast2)
	w.Put(1, "", values.Uint(42), row2.Word)
	w.End()
	row := row2.Open(w.BytesWritten())
	fmt.Println(row.Get(1, row2.Word).AsUint())
	// Output: 42
}
