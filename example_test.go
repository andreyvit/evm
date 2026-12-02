package evm_test

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/andreyvit/evm"
	"github.com/andreyvit/evm/evmcompiler"
	"github.com/andreyvit/evm/values"
)

func ExampleProgram() {
	module, err := evmcompiler.Compile("price.go", "func Total(price, qty int64) int64 { return price * qty }")
	if err != nil {
		panic(err)
	}
	program, err := evm.Link(module)
	if err != nil {
		panic(err)
	}
	total, err := program.LookupFunction("Total", nil)
	if err != nil {
		panic(err)
	}

	vm := program.AcquireVM(context.Background())
	defer vm.Release()
	// Two arguments, followed by one slot for the result.
	slots := []values.Value{values.Int(7), values.Int(3), {}}
	if err := vm.Run(total, slots); err != nil {
		panic(err)
	}
	fmt.Println(slots[2].AsInt())
	// Output: 21
}

func ExampleVM_NarrowBudget() {
	module, err := evmcompiler.Compile("job.go", "func Process() {}")
	if err != nil {
		panic(err)
	}
	program, err := evm.Link(module)
	if err != nil {
		panic(err)
	}
	process, err := program.LookupFunction("Process", nil)
	if err != nil {
		panic(err)
	}
	vm := program.AcquireVM(context.Background())
	defer vm.Release()

	// The host acquired the resource a minute before it called the guest.
	acquired := time.Now().Add(-time.Minute)
	// Keep the narrower budget for the whole call. Run releases it on return.
	vm.NarrowBudget(0, acquired.Add(30*time.Second))
	runErr := vm.Run(process, nil)
	fmt.Println(errors.Is(runErr, context.DeadlineExceeded))
	// Output: true
}
