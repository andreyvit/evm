// Package evm links compiled Go code and runs it in a register VM.
//
// # Calling guest code
//
// Compile source with [github.com/andreyvit/evm/evmcompiler.Compile], then
// pass the module and the same host packages to [Link]. Reuse the resulting
// [Program] and its resolved [Callable] across calls. Each concurrent caller
// acquires its own VM with [Program.AcquireVM] and returns it with [VM.Release].
// [VM.Run] takes argument slots followed by space for the results.
//
// # Host bindings and limits
//
// Use [github.com/andreyvit/evm/evmbind] to expose Go declarations and
// [github.com/andreyvit/evm/evmstd] to provide standard library packages.
// Set execution limits with [LinkOptions] or [VM.SetBudget]. Native functions
// that block must honor the VM context themselves.
//
// Bytecode is trusted compiler output. EVM does not validate arbitrary
// bytecode for safe execution or promise a stable on-disk bytecode format.
package evm
