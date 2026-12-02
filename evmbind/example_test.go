package evmbind_test

import (
	"fmt"
	"testing/fstest"

	"github.com/andreyvit/evm/evmbind"
)

func ExampleNew() {
	source := fstest.MapFS{"shop.go": {Data: []byte("package shop\nfunc Discount(price int64) int64")}}
	schema, err := evmbind.New("shop", source, evmbind.Options{
		Functions: map[string]any{"Discount": func(price int64) int64 { return price / 10 }},
	})
	if err != nil {
		panic(err)
	}
	// Pass this package to both the compiler and the linker.
	shop := schema.Bind(nil)
	fmt.Println(shop.Path, shop.Functions[0].Name)
	// Output: shop Discount
}
