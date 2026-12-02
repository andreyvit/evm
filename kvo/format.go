package kvo

import (
	"strconv"
	"strings"
)

// FmtContext supplies context for formatting KVO values.
type FmtContext struct{}

// Hex formats a word in uppercase hexadecimal with a trailing h.
func Hex(v uint64) string { return strings.ToUpper(strconv.FormatUint(v, 16)) + "h" }
