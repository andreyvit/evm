package evmruntime

// IncreaseTimeBudget adds milliseconds to the current scope, up to its hard limit.
func IncreaseTimeBudget(ms uint64)

// IncreaseMemBudget adds bytes and allocations to the invocation's soft limits.
func IncreaseMemBudget(bytes, allocs uint64)
