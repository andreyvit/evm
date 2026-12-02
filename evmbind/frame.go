package evmbind

import (
	"fmt"
	"reflect"
	"time"
	"unsafe"

	"github.com/andreyvit/evm"
	"github.com/andreyvit/evm/values"
)

// Frame gives a native wrapper access to the running VM, host object, and method receiver.
type Frame struct {
	*evm.VM
	Host, Receiver any
	s              *Schema
}

// New allocates cells against the active VM budget and panics if the allocation fails.
func (f *Frame) New(cells uint64) unsafe.Pointer {
	p, err := f.AllocCells(cells)
	if err != nil {
		panic(err)
	}
	return p
}

// String charges the string length and packs it for return to the guest.
func (f *Frame) String(x string) values.Value {
	if err := f.ChargeAllocation(uint64(len(x))); err != nil {
		panic(err)
	}
	return values.String(x)
}

// Callback binds a guest func() to its originating VM.
func (f *Frame) Callback(v values.Value) func() {
	if v.R == 0 {
		return nil
	}
	fn, err := f.Program().Callable(v)
	if err != nil {
		panic(err)
	}
	scope := f.VM.CallbackScope()
	return func() {
		if err := scope.WithCall(func(c *evm.VM) error {
			if err := c.Run(fn, nil); err != nil {
				c.PanicCallback(err)
			}
			return nil
		}); err != nil {
			panic(err)
		}
	}
}

// DecodeInterface extracts the native value for a guest interface argument.
func (f *Frame) DecodeInterface(v values.Value) any {
	x, err := f.s.nativeInterface(f.VM, v)
	if err != nil {
		panic(err)
	}
	return x
}

// EncodeInterface packs a native value with its program-local dynamic type.
func (f *Frame) EncodeInterface(x any) values.Value {
	if f.s.pointers[reflect.TypeOf(x)] == nil {
		v, err := f.VM.TypedInterfaceValue(x)
		if err != nil {
			panic(err)
		}
		return v
	}
	v, e := f.s.PackInterface(f.Program(), x)
	if e != nil {
		panic(e)
	}
	return v
}

// Function retains a typed callable, including its captured state.
func (f *Frame) Function(v values.Value) *evm.Callable {
	if v.R == 0 {
		return nil
	}
	if err := f.ChargeAllocation(uint64(unsafe.Sizeof(evm.Callable{}))); err != nil {
		panic(err)
	}
	fn, err := f.Program().Callable(v)
	if err != nil {
		panic(err)
	}
	return &fn
}

// EncodeFunction checks program ownership and the declared result signature.
func (f *Frame) EncodeFunction(name string, fn *evm.Callable) values.Value {
	n := f.s.src.nodes[name]
	if n == nil || n.kind != nodeRetainedFunction {
		panic(evm.ErrFunction)
	}
	v, err := fn.Value(f.Program(), n.functionSignature)
	if err != nil {
		panic(err)
	}
	return v
}

// DecodeAny converts a guest any value to its native representation.
func (f *Frame) DecodeAny(v values.Value) any {
	x, err := f.VM.NativeAny(v)
	if err != nil {
		panic(err)
	}
	return x
}

// EncodeAny packs a native value for a guest any slot.
func (f *Frame) EncodeAny(x any) values.Value {
	v, err := f.VM.AnyValue(x)
	if err != nil {
		panic(err)
	}
	return v
}

// DecodeTypedInterface uses the schema that owns the declared interface.
func (f *Frame) DecodeTypedInterface(name string, v values.Value) any {
	s := f.interfaceSchema(name)
	x, err := s.nativeInterface(f.VM, v)
	if err != nil {
		panic(err)
	}
	t := f.s.src.nodes[name].shape.Native.GoType
	if x != nil && !reflect.TypeOf(x).AssignableTo(t) {
		panic(fmt.Errorf("value %T does not implement native interface %s", x, t))
	}
	return x
}

// EncodeTypedInterface packs a value for the specified interface type.
func (f *Frame) EncodeTypedInterface(name string, x any) values.Value {
	s := f.interfaceSchema(name)
	if s.pointers[reflect.TypeOf(x)] == nil {
		v, err := f.VM.TypedInterfaceValue(x)
		if err != nil {
			panic(err)
		}
		return v
	}
	v, err := s.PackInterface(f.Program(), x)
	if err != nil {
		panic(err)
	}
	return v
}
func (f *Frame) interfaceSchema(name string) *Schema {
	n := f.s.src.nodes[name]
	if n == nil || n.kind != nodeInterface {
		panic("unknown interface binding: " + name)
	}
	if n.imported != nil {
		return n.imported
	}
	return f.s
}

// DecodeError preserves native and guest error identity across the binding.
func (f *Frame) DecodeError(v values.Value) error {
	x, err := f.VM.NativeError(v)
	if err != nil {
		panic(err)
	}
	return x
}

// Time preserves an exact native time value and accounts for its owned storage.
func (f *Frame) Time(t time.Time) values.Value {
	if err := f.ChargeAllocation(values.NativeTimeAllocBytes(t)); err != nil {
		panic(err)
	}
	return values.NativeTime(t)
}

// BoxedFunction retains a signature-polymorphic callable and its captures.
// The receiving host checks its signature. Ordinary any stays ordinary any.
func (f *Frame) BoxedFunction(v values.Value) *evm.Callable {
	if v.R == 0 {
		return nil
	}
	shape, value, err := f.Program().UnpackInterface(v)
	if err != nil {
		panic(err)
	}
	if shape == nil || shape.Kind != values.FunctionKind {
		panic(evm.ErrFunction)
	}
	return f.Function(value)
}

// CellField reads a logical field from a compact struct value.
func (f *Frame) CellField(name string, v values.Value, index int) values.Value {
	return f.s.src.nodes[name].shape.CellStruct.Get(v, index)
}

// PackCell constructs a compact struct value from its logical fields.
func (f *Frame) PackCell(name string, fields [2]values.Value) values.Value {
	return f.s.src.nodes[name].shape.CellStruct.Pack(fields)
}

// SetBorrowedBytesResult returns a slice backed by a declared borrow source.
func (f *Frame) SetBorrowedBytesResult(index int, data []byte) {
	v, err := f.VM.BorrowBytes(data)
	if err != nil {
		panic(err)
	}
	f.SetCallResult(index, v)
}

// ConcurrentInterfaceArgument constructs the host adapter for a verified receiver.
func ConcurrentInterfaceArgument[I any](f *Frame, name string, v values.Value) I {
	var zero I
	if v == (values.Value{}) {
		return zero
	}
	return f.concurrentInterface(f.s.src.nodes[name], v).Interface().(I)
}

func (f *Frame) concurrentInterface(n *node, v values.Value) reflect.Value {
	t := f.s.nodesByNative[n]
	if v == (values.Value{}) {
		return reflect.Zero(t)
	}
	methods := make(map[string]evm.Callable, len(n.shape.Methods))
	for _, m := range n.shape.Methods {
		sig := evm.Signature{}
		for _, arg := range m.Signature.Params {
			sig.Params = append(sig.Params, arg.Type)
		}
		for _, out := range m.Signature.Results {
			sig.Results = append(sig.Results, out.Type)
		}
		fn, err := f.LookupMethod(v, m.ID, sig)
		if err != nil {
			panic(err)
		}
		if err := fn.CheckConcurrentUse(); err != nil {
			panic(err)
		}
		methods[m.ID] = fn
	}
	result := reflect.ValueOf(f.s.interfaceAdapters[t](methods))
	if !result.IsValid() || !result.Type().Implements(t) {
		panic(fmt.Errorf("adapter must implement %s", t))
	}
	return result
}
