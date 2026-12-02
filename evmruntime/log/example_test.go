package log_test

import (
	"fmt"

	"github.com/andreyvit/evm/evmruntime/log"
)

type messageLog []string

func (l *messageLog) AddLog(s string) { *l = append(*l, s) }

func ExamplePrintf() {
	var messages messageLog
	log.Printf(&messages, "processed %d orders", 3)
	fmt.Println(messages[0])
	// Output: processed 3 orders
}
