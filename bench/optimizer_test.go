package bench_test

import (
	"context"
	"strings"
	"testing"

	"github.com/andreyvit/evm"
	"github.com/andreyvit/evm/bench/internal/optwork"
	"github.com/andreyvit/evm/evmcompiler"
	"github.com/andreyvit/evm/evmtest"
	"github.com/andreyvit/evm/values"
)

var optCases = []struct {
	name string
	fn   func(int, int) int
}{
	{"Digest", optwork.Digest}, {"Tariff", optwork.Tariff}, {"Histogram", optwork.Histogram}, {"Queue", optwork.Queue}, {"Channels", optwork.Channels}, {"Rounds", optwork.Rounds}, {"Stencil", optwork.Stencil},
}

func optimizerProgram(t testing.TB) *evm.Program {
	t.Helper()
	m, err := evmcompiler.Compile("kernels.go", optwork.Source)
	if err != nil {
		t.Fatal(err)
	}
	p, err := evm.Link(m)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestOptimizerKernels(t *testing.T) {
	vm := evmtest.New(optimizerProgram(t))
	for _, k := range optCases {
		for _, n := range []int{0, 1, 3, 16, 37, 512} {
			for seed := range 4 {
				var out [1]values.Value
				err := vm.Run(context.Background(), k.name, []values.Value{values.Int(int64(n)), values.Int(int64(seed))}, out[:])
				if err != nil || int(out[0].R) != k.fn(n, seed) {
					t.Fatalf("%s(%d,%d): %v, %v", k.name, n, seed, out, err)
				}
			}
		}
	}
}

func BenchmarkOptimizer(b *testing.B) {
	p := optimizerProgram(b)
	for _, k := range optCases {
		b.Run(k.name, func(b *testing.B) {
			const n = 512
			vm := evmtest.New(p)
			ctx := context.Background()
			var out [1]values.Value
			var want [4]int
			for i := range want {
				want[i] = k.fn(n, i)
			}
			args := [2]values.Value{values.Int(n), {}}
			// Warm the callable window and keep validation identical in both binaries.
			if err := vm.Run(ctx, k.name, args[:], out[:]); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for j := range b.N {
				if err := vm.Reset(); err != nil {
					b.Fatal(err)
				}
				seed := j & 3
				args[1] = values.Int(int64(seed))
				if err := vm.Run(ctx, k.name, args[:], out[:]); err != nil || int(out[0].R) != want[seed] {
					b.Fatalf("seed %d: %v, %v", seed, out, err)
				}
			}
		})
	}
}

func BenchmarkStringBranch(b *testing.B) {
	m, err := evmcompiler.Compile("branches.go", `func LE(a, b string) int {
		n := 0
		for i := 0; i < 128; i++ { if a <= b { n++ } }
		return n
	}
	func GE(a, b string) int {
		n := 0
		for i := 0; i < 128; i++ { if a >= b { n++ } }
		return n
	}`)
	if err != nil {
		b.Fatal(err)
	}
	p, err := evm.Link(m)
	if err != nil {
		b.Fatal(err)
	}
	prefix := strings.Repeat("x", 256)
	for _, name := range []string{"LE", "GE"} {
		fn, err := p.LookupFunction(name, nil)
		if err != nil {
			b.Fatal(err)
		}
		for _, tc := range []struct{ name, a, b string }{
			{"Short", "ant", "bee"},
			{"ShortReversed", "bee", "ant"},
			{"DifferentLengths", "key", "keys"},
			{"LongPrefix", prefix + "a", prefix + "b"},
			{"Equal", prefix, strings.Clone(prefix)},
		} {
			b.Run(name+"/"+tc.name, func(b *testing.B) {
				vm := p.AcquireVM(context.Background())
				defer vm.Release()
				vm.SetBudget(evm.Limits{})
				slots := []values.Value{values.String(tc.a), values.String(tc.b), {}}
				var want int64
				if name == "LE" && tc.a <= tc.b || name == "GE" && tc.a >= tc.b {
					want = 128
				}
				if err := vm.Run(fn, slots); err != nil || slots[2].AsInt() != want {
					b.Fatalf("got %d, %v, want %d", slots[2].AsInt(), err, want)
				}
				b.ReportAllocs()
				for b.Loop() {
					if err := vm.Run(fn, slots); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
