package evmasm_test

import (
	"fmt"

	"github.com/andreyvit/evm/evmasm"
)

func ExampleAssemble() {
	module, err := evmasm.Assemble(`func square i64 -> i64
  registers 1 0
  mul.i64 r0 r0 r0
  ret
end`)
	if err != nil {
		panic(err)
	}
	fmt.Println(module.Functions[0].Name)
	// Output: square
}
