package nativebind_test

import (
	"fmt"
	"reflect"
	"unsafe"

	"github.com/andreyvit/evm/nativebind"
	"github.com/andreyvit/evm/values"
)

func ExampleBindFields() {
	type Order struct{ Total int64 }
	binding := nativebind.BindFields(reflect.TypeFor[Order](), nil, nativebind.Automatic)
	total := binding.Field("Total")
	order := Order{Total: 5}
	fmt.Println(total.Get(unsafe.Pointer(&order)).AsInt())
	total.Set(unsafe.Pointer(&order), values.Int(7))
	fmt.Println(order.Total)
	// Output:
	// 5
	// 7
}
