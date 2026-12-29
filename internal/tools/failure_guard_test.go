package tools

import (
	"errors"
	"testing"
	"time"
)

func TestFailureGuardRecordsTrip(t *testing.T) {
	saved := failures
	failures = &failureGuard{now: time.Now}
	t.Cleanup(func() { failures = saved })

	boom := errors.New("exit status 1")
	failures.observe("bash", boom)
	if TakeFailureGuardTripped() {
		t.Fatal("one failure is not a trip")
	}
	failures.observe("bash", boom)
	if !TakeFailureGuardTripped() {
		t.Fatal("two failures of the same tool in a row should trip the guard")
	}
	if TakeFailureGuardTripped() {
		t.Fatal("taking the trip clears it")
	}
}
