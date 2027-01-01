package evmcompiler_test

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/andreyvit/evm"
	"github.com/andreyvit/evm/evmcompiler"
	"github.com/andreyvit/evm/evmtest"
	"github.com/andreyvit/evm/values"
)

func TestNoOptimization(t *testing.T) {
	const src = `import "port"
func Run(n int, x float64) float64 {
 var a float64
 for i:=0; i<n; i++ {
  a += x * float64(i)
  x += 0.5
 }
 if n != 0 { a += float64(port.Mark(n+1)) }
 return a
}`
	pkg := evm.Package{Path: "port", Functions: []evm.ExternalFunction{{Name: "Mark", Signature: evm.Signature{Params: []*values.Type{values.IntType}, Results: []*values.Type{values.IntType}}, Direct: evm.DirectUnary(func(x uint64) uint64 { return x + 1 })}}}
	for _, raw := range []bool{false, true} {
		m, err := (evmcompiler.Options{NoOptimization: raw}).Compile("example.go", src, pkg)
		if err != nil {
			t.Fatal(err)
		}
		p, err := evm.Link(m, pkg)
		if err != nil {
			t.Fatal(err)
		}
		listing := m.Disassemble()
		if raw {
			for _, fused := range []string{"add.imm.i64", "loop.lt.i64", "add.mul.f64", "call.host.uu"} {
				if strings.Contains(listing, fused) {
					t.Fatalf("raw listing contains %s:\n%s", fused, listing)
				}
			}
			if !strings.Contains(listing, "call.host ") || p.DisassembleFloatLoops() != "" {
				t.Fatalf("unexpected debug program:\n%s", listing)
			}
		}
		var out [1]values.Value
		vm := evmtest.New(p)
		for _, n := range []int{0, 1, 15, 256} {
			x, want := 1.25, 0.0
			for i := 0; i < n; i++ {
				want += x * float64(i)
				x += 0.5
			}
			if n != 0 {
				want += float64(n + 2)
			}
			err = vm.Run(context.Background(), "Run", []values.Value{values.Int(int64(n)), values.Float(1.25)}, out[:])
			if err != nil || out[0].AsFloat() != want {
				t.Fatalf("raw=%v n=%d: got %v (%v), want %v", raw, n, out[0], err, want)
			}
		}
	}
}

func TestStringBranchComparison(t *testing.T) {
	const src = `type Key string
	func LE(a, b string) bool { if a <= b { return true }; return false }
	func GE(a, b Key) bool { if a >= b { return true }; return false }
	func NE(a, b string) bool { if a != b { return true }; return false }
	func Value(a, b string) bool { return a >= b }
	func Shared(a, b string) bool { le := a <= b; if le { return le }; return false }
	func Ordered(a, b float64) bool { if a <= b || a >= b { return true }; return false }`
	for _, raw := range []bool{false, true} {
		m, err := (evmcompiler.Options{NoOptimization: raw}).Compile("branches.go", src)
		if err != nil {
			t.Fatal(err)
		}
		for i, f := range m.Functions {
			count := make(map[evm.Opcode]int)
			for _, ins := range f.Code {
				count[ins.Op()]++
			}
			var ok bool
			switch {
			case f.Name == "Ordered":
				continue
			case f.Name == "NE":
				ok = count[evm.OpEqStr] == 1 && (count[evm.OpEqR] > 0) == raw
			case !raw && (f.Name == "LE" || f.Name == "GE"):
				ok = count[evm.OpLtStr] == 1 && count[evm.OpEqStr] == 0 && count[evm.OpOr] == 0 && count[evm.OpEqR] == 0
			default:
				ok = count[evm.OpLtStr] == 1 && count[evm.OpEqStr] == 1 && count[evm.OpOr] == 1
			}
			if !ok {
				t.Errorf("raw=%v unexpected comparison:\n%s", raw, m.DisassembleFunction(i))
			}
		}
		p, err := evm.Link(m)
		if err != nil {
			t.Fatal(err)
		}
		vm := evmtest.New(p)
		var out [1]values.Value
		for _, pair := range [][2]string{{"", ""}, {"", "x"}, {"same", "same"}, {"ab", "abc"}, {"a\xff", "a\x00"}} {
			a, b := pair[0], pair[1]
			args := []values.Value{values.String(a), values.String(b)}
			for _, tc := range []struct {
				name string
				want bool
			}{
				{"LE", a <= b}, {"GE", a >= b}, {"NE", a != b},
				{"Value", a >= b}, {"Shared", a <= b},
			} {
				if err := vm.Run(context.Background(), tc.name, args, out[:]); err != nil || out[0].AsBool() != tc.want {
					t.Errorf("raw=%v %s(%q, %q) = %v, %v, want %v", raw, tc.name, a, b, out[0], err, tc.want)
				}
			}
		}
		args := []values.Value{values.Float(math.NaN()), values.Float(1)}
		if err := vm.Run(context.Background(), "Ordered", args, out[:]); err != nil || out[0].AsBool() {
			t.Errorf("raw=%v Ordered(NaN, 1) = %v, %v", raw, out[0], err)
		}
		vm.Release()
	}
}
