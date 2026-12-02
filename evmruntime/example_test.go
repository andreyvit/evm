package evmruntime_test

import (
	"fmt"

	"github.com/andreyvit/evm/evmruntime"
)

func ExampleAmbient_CloneWith() {
	var empty *evmruntime.Ambient
	page := empty.CloneWith(map[string]any{"theme": "light", "lang": "en"})
	panel := page.CloneWith(map[string]any{"theme": "dark"})
	fmt.Println(page.Get("theme"), panel.Get("theme"), panel.Get("lang"))
	// Output: light dark en
}
