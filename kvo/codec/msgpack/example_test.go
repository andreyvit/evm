package msgpack_test

import (
	"fmt"

	"github.com/andreyvit/evm/kvo/codec/msgpack"
)

func ExampleTryOpen() {
	// A MessagePack string with a two-byte payload.
	v, err := msgpack.TryOpen([]byte{0xa2, 'G', 'o'})
	if err != nil {
		panic(err)
	}
	fmt.Println(string(v.Bytes()))
	_, err = msgpack.TryOpen([]byte{0xa2, 'G'})
	fmt.Println(err != nil)
	// Output:
	// Go
	// true
}
