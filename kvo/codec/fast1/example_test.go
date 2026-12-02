package fast1_test

import (
	"fmt"

	"github.com/andreyvit/evm/kvo/codec/fast1"
)

func ExampleUpdateRecord() {
	original := fast1.EmptyRecord(nil)
	root := fast1.UpdateRecord(original)
	root.Set(7, 42)
	updated := root.Record().PackedRecord()
	fmt.Println(original.Root().Get(7), updated.Root().Get(7))
	// Output: 0 42
}
