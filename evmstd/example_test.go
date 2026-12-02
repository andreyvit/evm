package evmstd_test

import (
	"context"
	"fmt"

	"github.com/andreyvit/evm"
	"github.com/andreyvit/evm/evmcompiler"
	"github.com/andreyvit/evm/evmstd"
	"github.com/andreyvit/evm/values"
)

func ExamplePackages() {
	packages := evmstd.Packages()
	module, err := evmcompiler.Compile("format.go", `import "encoding/hex"
func Format(data []byte) string { return hex.EncodeToString(data) }`, packages...)
	if err != nil {
		panic(err)
	}
	program, err := evm.Link(module, packages...)
	if err != nil {
		panic(err)
	}
	format, err := program.LookupFunction("Format", nil)
	if err != nil {
		panic(err)
	}
	vm := program.AcquireVM(context.Background())
	defer vm.Release()
	data, err := vm.BorrowBytes([]byte{0xca, 0xfe})
	if err != nil {
		panic(err)
	}
	slots := []values.Value{data, {}}
	if err := vm.Run(format, slots); err != nil {
		panic(err)
	}
	fmt.Println(slots[1].AsString())
	// Output: cafe
}
