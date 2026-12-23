package cmd

import "testing"

// A failed update is reported as a message, without cobra's usage dump after it.
func TestUpdateCmdSilencesUsage(t *testing.T) {
	if !updateCmd.SilenceUsage {
		t.Error("bai update must not print its usage when the update fails")
	}
}
