package log

import "fmt"

// LoggingContext receives one formatted message per guest log call.
type LoggingContext interface {
	AddLog(str string)
}

// Print writes the arguments formatted by fmt.Sprint to ctx.
func Print(ctx LoggingContext, v ...any) { ctx.AddLog(fmt.Sprint(v...)) }

// Println writes one line formatted by fmt.Sprintln to ctx.
func Println(ctx LoggingContext, v ...any) { ctx.AddLog(fmt.Sprintln(v...)) }

// Printf formats the message with fmt.Sprintf and writes it to ctx.
func Printf(ctx LoggingContext, format string, v ...any) { ctx.AddLog(fmt.Sprintf(format, v...)) }
