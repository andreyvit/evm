package evm_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/andreyvit/evm"
	"github.com/andreyvit/evm/evmcompiler"
	"github.com/andreyvit/evm/evmtest"
	"github.com/andreyvit/evm/values"
)

func TestWallAndSectionBudgets(t *testing.T) {
	for _, tc := range []struct {
		name, body     string
		outer, inner   uint64
		whole, section time.Duration
		wait           bool
		want           error
	}{
		{"run deadline", "for {}", 1 << 48, 0, 5 * time.Millisecond, 0, false, context.DeadlineExceeded},
		{"section deadline", "host.Open(); for {}", 1 << 48, 0, 0, 5 * time.Millisecond, false, context.DeadlineExceeded},
		{"expired section deadline", "host.Open(); return 42", 50000, 0, 0, -time.Second, false, context.DeadlineExceeded},
		{"section steps", "host.Open(); for {}", 1 << 48, 37, 0, 0, false, evm.ErrSteps},
		{"external crosses deadline", "host.Open(); host.Wait(); host.End()", 50000, 0, 0, 10 * time.Millisecond, true, context.DeadlineExceeded},
		{"return restores parent", "host.Open(); host.End(); host.Wait(); for i:=0;i<1000;i++ { sum+=i }", 100000, 10, 0, 10 * time.Millisecond, true, nil},
		{"sections keep charging parent", "for { host.Open(); host.End() }", 1000, 50, 0, time.Second, false, evm.ErrSteps},
		{"nested parent fuel wins", "host.Open(); host.Open(); for {}", 100000, 37, 0, 0, false, evm.ErrSteps},
		{"caller deadline wins", "host.Open(); for {}", 1 << 48, 0, 8 * time.Millisecond, time.Minute, false, context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stack []*evm.BudgetScope
			p := evm.Package{Path: "host", Functions: []evm.ExternalFunction{
				{Name: "Open", Call: func(c *evm.VM) error {
					n := tc.inner
					if len(stack) > 0 {
						n = 1 << 40
					}
					var deadline time.Time
					if tc.section != 0 {
						deadline = time.Now().Add(tc.section)
					}
					stack = append(stack, c.NarrowBudget(n, deadline))
					return nil
				}},
				{Name: "End", Call: func(c *evm.VM) error {
					k := len(stack) - 1
					s := stack[k]
					stack = stack[:k]
					return s.End(c)
				}},
				{Name: "Wait", Call: func(c *evm.VM) error {
					if tc.wait {
						time.Sleep(25 * time.Millisecond)
					}
					return nil
				}},
			}}
			source := "var sum int\nfunc Main() int { " + tc.body + "; return sum }"
			if strings.Contains(tc.body, "host.") {
				source = "import \"host\"\n" + source
			}
			m, err := evmcompiler.Compile("script.go", source, p)
			if err != nil {
				t.Fatal(err)
			}
			prog, err := evm.Link(m, p)
			if err != nil {
				t.Fatal(err)
			}
			out := []values.Value{values.Int(-1)}
			err = evmtest.New(prog).RunWithBudget(context.Background(), "Main", nil, out, evm.Budget{Steps: tc.outer, Duration: tc.whole})
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if err != nil && out[0].AsInt() != -1 {
				t.Fatal("published results after failure")
			}
		})
	}
}

func TestAdjustableBudgets(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       error
	}{
		{"extend scope", "host.Open(); evmruntime.IncreaseTimeBudget(50); host.Wait(); host.End()", nil},
		{"soft expiry", "host.Open(); host.Wait(); host.End()", context.DeadlineExceeded},
		{"hard cap", "host.Open(); evmruntime.IncreaseTimeBudget(^uint64(0)); host.WaitLong(); host.End()", context.DeadlineExceeded},
		{"restore parent", "host.Open(); evmruntime.IncreaseTimeBudget(50); host.End(); host.WaitLong()", nil},
		{"allocation extension", "evmruntime.IncreaseMemBudget(4096,100); x:=make([]byte,2048); host.Size(len(x))", nil},
		{"allocation cap", "evmruntime.IncreaseMemBudget(^uint64(0),^uint64(0)); x:=make([]byte,8192); host.Size(len(x))", evm.ErrAllocation},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var scope *evm.BudgetScope
			p := evm.Package{Path: "host", Functions: []evm.ExternalFunction{
				{Name: "Open", Call: func(c *evm.VM) error {
					scope = c.NarrowTimeBudget(10*time.Millisecond, 50*time.Millisecond)
					return nil
				}},
				{Name: "End", Call: func(c *evm.VM) error { return scope.End(c) }},
				{Name: "Wait", Call: func(c *evm.VM) error { time.Sleep(25 * time.Millisecond); return nil }},
				{Name: "WaitLong", Call: func(c *evm.VM) error { time.Sleep(70 * time.Millisecond); return nil }},
				{Name: "Size", Signature: evm.Signature{Params: []*values.Type{values.IntType}}, Call: func(c *evm.VM) error { return nil }},
			}}
			imports := `import "host";`
			if strings.Contains(tc.body, "evmruntime.") {
				imports += `import "evmruntime";`
			}
			m, err := evmcompiler.Compile("main.go", imports+"func Main(){"+tc.body+"}", p)
			if err != nil {
				t.Fatal(err)
			}
			program, err := evm.Link(m, p)
			if err != nil {
				t.Fatal(err)
			}
			vm := evmtest.New(program)
			err = vm.RunWithBudget(context.Background(), "Main", nil, nil, evm.Budget{UnlimitedSteps: true, Duration: time.Second, AllocationBytes: 1024, HardAllocationBytes: 4096})
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestRunScopeCountsAgeBeforeGuestEntry(t *testing.T) {
	m, err := evmcompiler.Compile("run.go", "func Main() int {return 42}")
	if err != nil {
		t.Fatal(err)
	}
	p, err := evm.Link(m)
	if err != nil {
		t.Fatal(err)
	}
	detached := false
	ctx := evm.WithRunScope(t.Context(), func(vm *evm.VM) func() {
		vm.NarrowTimeBudgetFrom(time.Now().Add(-time.Minute), time.Second, time.Hour)
		return func() { detached = true }
	})
	out := []values.Value{values.Int(-1)}
	err = evmtest.New(p).Run(ctx, "Main", nil, out)
	if !errors.Is(err, context.DeadlineExceeded) || !detached || out[0].AsInt() != -1 {
		t.Fatalf("run returned %v, cleanup %v, result %v", err, detached, out)
	}
}

func TestCheckBudget(t *testing.T) {
	t.Run("soft deadline", func(t *testing.T) {
		var scope *evm.BudgetScope
		var checkErr error
		p := evm.Package{Path: "host", Functions: []evm.ExternalFunction{
			{Name: "Run", Call: func(c *evm.VM) error {
				scope = c.NarrowTimeBudget(10*time.Millisecond, time.Second)
				defer scope.End(c)
				if err := c.CheckBudget(); err != nil {
					return err
				}
				time.Sleep(25 * time.Millisecond)
				checkErr = c.CheckBudget()
				return checkErr
			}},
		}}
		m, err := evmcompiler.Compile("main.go", `import "host"; func Main(){ host.Run() }`, p)
		if err != nil {
			t.Fatal(err)
		}
		program, err := evm.Link(m, p)
		if err != nil {
			t.Fatal(err)
		}
		err = evmtest.New(program).RunWithBudget(context.Background(), "Main", nil, nil, evm.Budget{UnlimitedSteps: true, Duration: time.Second})
		if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(checkErr, context.DeadlineExceeded) {
			t.Fatalf("got run=%v check=%v, want DeadlineExceeded", err, checkErr)
		}
	})

	t.Run("canceled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		var checkErr error
		p := evm.Package{Path: "host", Functions: []evm.ExternalFunction{
			{Name: "Run", Call: func(c *evm.VM) error {
				cancel()
				checkErr = c.CheckBudget()
				return checkErr
			}},
		}}
		m, err := evmcompiler.Compile("main.go", `import "host"; func Main(){ host.Run() }`, p)
		if err != nil {
			t.Fatal(err)
		}
		program, err := evm.Link(m, p)
		if err != nil {
			t.Fatal(err)
		}
		err = evmtest.New(program).RunWithBudget(ctx, "Main", nil, nil, evm.Budget{UnlimitedSteps: true, Duration: time.Second})
		if !errors.Is(err, context.Canceled) || !errors.Is(checkErr, context.Canceled) {
			t.Fatalf("got run=%v check=%v, want Canceled", err, checkErr)
		}
	})
}
