package kvo

import "time"

// TimeOffsetMicros is offset to Time.UnixMicro() that kvo stores, chosen
// such that time.Time{}.UnixMicro() = -TimeOffsetMicros. With this offset,
// 0 micros correspond to zero time instead of Unix epoch, and we can treat
// all times as unsigned integers.
const TimeOffsetMicros = 62_135_596_800_000_000

// TimeToUint64 encodes microseconds relative to Go's zero time for legacy [TTime] fields.
func TimeToUint64(t time.Time) uint64 {
	if t.IsZero() {
		return 0
	}
	return uint64(t.UnixMicro()) + TimeOffsetMicros
}

// Uint64ToTime decodes a legacy [TTime] word. Zero yields the Go zero time.
func Uint64ToTime(u uint64) time.Time {
	if u == 0 {
		return time.Time{}
	}
	return time.UnixMicro(int64(u) - TimeOffsetMicros)
}
