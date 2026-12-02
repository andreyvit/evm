package evmcompiler_test

import (
	"fmt"

	"github.com/andreyvit/evm/evmcompiler"
)

func ExampleCompileFiles() {
	module, err := evmcompiler.CompileFiles(map[string]string{
		"rate.go":  "package pricing\nconst Rate = 3",
		"total.go": "package pricing\nfunc Total(qty int) int { return Rate * qty }",
	})
	if err != nil {
		panic(err)
	}
	fmt.Println(module.Functions[0].Name)
	// Output: Total
}
