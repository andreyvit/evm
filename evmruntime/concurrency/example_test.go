package concurrency_test

import (
	"fmt"
	"time"

	"github.com/andreyvit/evm/evmruntime/concurrency"
)

func ExampleCache_InvalidateIfCurrent() {
	var cache concurrency.Cache[string, int]
	first := cache.Set("price", 10, time.Time{})
	cache.Set("price", 12, time.Time{})
	cache.InvalidateIfCurrent("price", first)
	entry, ok := cache.Get("price")
	fmt.Println(entry.Value, ok)
	// Output: 12 true
}
