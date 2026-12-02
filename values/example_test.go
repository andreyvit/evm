package values_test

import (
	"fmt"

	"github.com/andreyvit/evm/values"
)

func ExampleValue() {
	// The host signature tells us which accessor matches each slot.
	args := []values.Value{values.String("Ada"), values.Int(42)}
	fmt.Println(args[0].AsString(), args[1].AsInt())
	// Output: Ada 42
}
