package evm

import (
	"fmt"
	"slices"
	"strings"
	"unsafe"

	"github.com/andreyvit/evm/values"
)

// Callable retains a linked function and its optional captures or bound receiver.
// Copies share the same captures. The zero value is a nil function.
type Callable struct {
	*callTarget
	captures unsafe.Pointer
}

type callTarget struct {
	program   *Program
	index     int
	number    uint64
	signature *Signature
}

// FunctionOf annotates a retained callable in a binding declaration. S is the
// required function signature. Use any for host-checked registrations.
type FunctionOf[S any] = Callable

// ConcurrentFunctionOf marks a host parameter for a retained callback that may run
// concurrently. The compiler verifies its receiver and captures at the call site.
type ConcurrentFunctionOf[S any] = Callable

// linkCallables gives host entries stable function references, including entries
// that never occur as function values in bytecode. Existing numbers stay valid.
func (p *Program) linkCallables() {
	p.entryNumbers = make([]uint64, len(p.functions))
	for i, ref := range p.functionRefs {
		if !ref.Native {
			p.entryNumbers[ref.Index] = uint64(i + 1)
		}
	}
	for i := range p.functions {
		f := &p.functions[i]
		if index, ok := p.entries[f.Name]; ok && index == i && p.entryNumbers[i] == 0 {
			p.functionRefs = append(p.functionRefs, FunctionRef{Index: uint32(i)})
			p.entryNumbers[i] = uint64(len(p.functionRefs))
		}
	}
	p.targets = make([]callTarget, len(p.functionRefs))
	for i, ref := range p.functionRefs {
		var sig *Signature
		idx := -1
		if ref.Native {
			sig = &p.native(ref.Index).Signature
		} else {
			idx = int(ref.Index)
			sig = &p.functions[idx].Signature
		}
		p.targets[i] = callTarget{p, idx, uint64(i + 1), sig}
	}
}

// LookupFunction resolves a named entry and checks its full signature when want is non-nil.
func (p *Program) LookupFunction(name string, want *Signature) (Callable, error) {
	idx, ok := p.entries[name]
	if !ok {
		return Callable{}, fmt.Errorf("unknown function %q: %w", name, ErrFunction)
	}
	fn := Callable{callTarget: &p.targets[p.entryNumbers[idx]-1]}
	if want != nil {
		if err := fn.CheckSignature(*want); err != nil {
			return Callable{}, err
		}
	}
	return fn, nil
}

func signatureText(sig Signature) string {
	names := func(types []*values.Type) string {
		out := make([]string, len(types))
		for i, t := range types {
			if t == nil {
				out[i] = "<nil>"
			} else {
				out[i] = t.Name()
			}
		}
		return strings.Join(out, ", ")
	}
	return "func(" + names(sig.Params) + ") (" + names(sig.Results) + ")"
}

// CheckSignature returns an error if the callable does not match the supplied parameter
// and result types.
func (f Callable) CheckSignature(want Signature) error {
	if f.callTarget == nil {
		return ErrNilFunction
	}
	if !sameSignature(*f.signature, want) {
		return fmt.Errorf("%w: %s has %s, want %s", ErrFunction, f.Name(), signatureText(*f.signature), signatureText(want))
	}
	return nil
}

// CheckConcurrentUse lets a host require capture verification at registration. Plain
// guest functions have no captures. A host that accepts bytecode directly must
// trust its producer, as it does for other compiler metadata.
func (f Callable) CheckConcurrentUse() error {
	if f.callTarget == nil {
		return ErrNilFunction
	}
	if f.number == boundMethodValue && f.captures != nil {
		ref := (*boundMethod)(f.captures).ref
		if !ref.Native && f.program.functions[ref.Index].CapturesVerifiedForConcurrency {
			return nil
		}
	}
	if f.index >= 0 && (!f.HasCaptures() || f.program.functions[f.index].CapturesVerifiedForConcurrency) {
		return nil
	}
	return fmt.Errorf("%w: callback captures require verification for concurrent use", ErrFunction)
}

func (f Callable) guestValue() values.Value {
	return values.Value{R: f.number, P: f.captures}
}

// Value packs the callable for use as a guest function. It checks the destination program
// and signature. A nil callable produces a zero value.
func (f *Callable) Value(p *Program, signature Signature) (values.Value, error) {
	if f == nil || f.callTarget == nil {
		return values.Value{}, nil
	}
	if f.program != p || !sameSignature(*f.signature, signature) {
		return values.Value{}, ErrFunction
	}
	if f.number == boundMethodValue {
		b := (*boundMethod)(f.captures)
		typ, err := NewNativeFunctionType(*f.signature)
		if err != nil {
			return values.Value{}, err
		}
		nargs, nresults := len(f.signature.Params), len(f.signature.Results)
		return p.NativeFunction(typ, func(vm *VM) error {
			if err := vm.ChargeAllocation(uint64(nargs+nresults) * uint64(unsafe.Sizeof(values.Value{}))); err != nil {
				return err
			}
			args := make([]values.Value, nargs)
			for i := range args {
				args[i] = vm.CallArgument(i)
			}
			out := make([]values.Value, nresults)
			if err := vm.runBoundMethod(b, args, out); err != nil {
				return err
			}
			for i, v := range out {
				vm.SetCallResult(i, v)
			}
			return nil
		})
	}
	return f.guestValue(), nil
}

// Callable retains an argument whose declared guest type is a function.
func (p *Program) Callable(v values.Value) (Callable, error) {
	if v.R == 0 {
		return Callable{}, ErrNilFunction
	}
	if v.R == nativeFunctionValue {
		n, err := p.nativeFunction(v)
		if err != nil {
			return Callable{}, err
		}
		return Callable{&n.target, v.P}, nil
	}
	if v.R > uint64(len(p.targets)) {
		return Callable{}, ErrFunction
	}
	t := &p.targets[v.R-1]
	if (t.index >= 0 && len(p.functions[t.index].Captures) != 0) != (v.P != nil) {
		return Callable{}, ErrFunction
	}
	return Callable{t, v.P}, nil
}

// AcceptsBorrowedBytes reports whether the compiler tracks byte arguments from domain.
func (f Callable) AcceptsBorrowedBytes(domain string) bool {
	return f.callTarget != nil && f.index >= 0 && slices.Contains(f.program.functions[f.index].CallbackByteDomains, domain)
}

// HasCaptures reports whether the callable carries a closure environment or a bound
// receiver.
func (f Callable) HasCaptures() bool { return f.callTarget != nil && f.captures != nil }

// Program returns the program that owns the callable, or nil for a nil function.
func (f Callable) Program() *Program {
	if f.callTarget == nil {
		return nil
	}
	return f.program
}

// Name returns the linked guest function name, or an empty string for a nil or native
// function.
func (f Callable) Name() string {
	if f.callTarget == nil || f.index < 0 {
		return ""
	}
	return f.program.functions[f.index].Name
}

// Signature returns a copy of the callable's parameter and result lists.
func (f Callable) Signature() Signature {
	if f.callTarget == nil {
		return Signature{}
	}
	return copySignature(*f.signature)
}

// CheckConcurrentBorrow checks the guest registration site. Checking only the
// method body would let an indirect registration reuse a proof from a different
// receiver without checking later writes to this one.
func (vm *VM) CheckConcurrentBorrow(parameter int) error {
	if vm.hostPC != 0 {
		if site, ok := vm.program.functions[vm.hostCaller].ConcurrentBorrowCalls[vm.hostPC-1]; ok && slices.Contains(site, parameter) {
			return nil
		}
	}
	return fmt.Errorf("%w: concurrent registration requires a compiler-checked borrow", ErrFunction)
}
