package domain

import (
	"testing"
	"time"
)

// now() is compared with datetime columns, which hold naive UTC, so it is
// rendered in UTC whatever the server's zone; today() is the calendar date in
// the context's zone.
func TestNowIsUTCAndTodayIsLocal(t *testing.T) {
	plus8 := time.FixedZone("UTC+8", 8*3600)
	// 2026-09-11 02:30 UTC is 10:30 the same day at +08:00; 20:00 UTC on the
	// 10th is 04:00 on the 11th there.
	fc := &FunctionContext{Now: time.Date(2026, 9, 11, 10, 30, 0, 0, plus8), Timezone: plus8}
	if got := builtinFunctions["now"](fc); got != "2026-09-11 02:30:00" {
		t.Errorf("now = %v, want the UTC time 2026-09-11 02:30:00", got)
	}
	if got := evaluateDateExpression(fc, "now()"); got != "2026-09-11 02:30:00" {
		t.Errorf("now() = %v, want the UTC time 2026-09-11 02:30:00", got)
	}
	late := &FunctionContext{Now: time.Date(2026, 9, 10, 20, 0, 0, 0, time.UTC), Timezone: plus8}
	if got := builtinFunctions["today"](late); got != "2026-09-11" {
		t.Errorf("today = %v, want the +08:00 calendar date 2026-09-11", got)
	}
}
