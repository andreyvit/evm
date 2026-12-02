package evmtest_test

import (
	"context"
	"errors"
	"fmt"

	"github.com/andreyvit/evm"
	"github.com/andreyvit/evm/evmcompiler"
	"github.com/andreyvit/evm/evmtest"
)

func ExampleSession_RunWithBudget() {
	module, err := evmcompiler.Compile("loop.go", "func Loop() { for {} }")
	if err != nil {
		panic(err)
	}
	program, err := evm.Link(module)
	if err != nil {
		panic(err)
	}
	session := evmtest.New(program)
	defer session.Release()
	err = session.RunWithBudget(context.Background(), "Loop", nil, nil, evm.Limits{Steps: 100})
	fmt.Println(errors.Is(err, evm.ErrSteps))
	// Output: true
}
