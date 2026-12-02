// Package evmcompiler compiles sequential Go 1.23 to EVM bytecode.
// Only supplied package declarations are visible; it never imports native Go
// packages or uses reflection. Unsupported syntax is a compile error.
package evmcompiler

import (
	"fmt"
	"strings"

	"github.com/andreyvit/evm"
)

// MaxSourceSize limits the size of guest source accepted by the compiler, in bytes.
const MaxSourceSize = 1 << 20

// Diagnostic pairs a compiler message with its source location.
type Diagnostic struct {
	Position evm.SourcePosition
	Message  string
}

// Error formats compiler diagnostics for display.
func (d Diagnostic) Error() string {
	return fmt.Sprintf("%s:%d:%d: %s", d.Position.File, d.Position.Line, d.Position.Column, d.Message)
}

// Diagnostics contains the errors reported for one compilation.
type Diagnostics []Diagnostic

// Error formats compiler diagnostics for display.
func (d Diagnostics) Error() string {
	lines := make([]string, len(d))
	for i, e := range d {
		lines[i] = e.Error()
	}
	return strings.Join(lines, "\n")
}

// Compile type-checks Go 1.23 source against explicitly imported virtual
// packages and lowers supported operations to fixed64 EVM bytecode.
// Unsupported operations return diagnostics; no partial module is returned.
func Compile(filename, source string, packages ...evm.Package) (*evm.Module, error) {
	return Options{}.Compile(filename, source, packages...)
}

// Options controls optional EVM code generation. The zero value enables all passes.
type Options struct {
	NoOptimization bool
	// LoweredStmtNesting raises MaxStmtNesting for Go that a frontend generated
	// from source it has already checked with CheckLimits. It is the nesting
	// that the frontend's lowering puts around the author's statements.
	LoweredStmtNesting int
}

// Compile emits Go SSA operations directly when NoOptimization is set.
// Link honors the same choice for the lifetime of the resulting program.
func (o Options) Compile(filename, source string, packages ...evm.Package) (m *evm.Module, err error) {
	return o.CompileFiles(map[string]string{filename: source}, packages...)
}

// CompileFiles compiles one package from named source files. Files share
// declarations; imports keep ordinary Go file scope. Input order is deterministic.
func CompileFiles(sources map[string]string, packages ...evm.Package) (*evm.Module, error) {
	return Options{}.CompileFiles(sources, packages...)
}

// CompileFiles compiles one package from named source files using these options.
func (o Options) CompileFiles(sources map[string]string, packages ...evm.Package) (m *evm.Module, err error) {
	defer CatchInternalError(&err)
	m, err = compileTypedFiles(sources, throwaway(packages), o)
	if crossCheck != nil {
		crossCheck(sources, packages, o, m, err)
	}
	return m, err
}

// crossCheck, when set, receives every package-list compile; see crosscheck.go.
var crossCheck func(sources map[string]string, packages []evm.Package, options Options, m *evm.Module, err error)
