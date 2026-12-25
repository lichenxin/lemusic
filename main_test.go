package main

import "testing"

func TestConfigVersion(t *testing.T) {
	if got := configVersion(); got != "1.0.0" {
		t.Fatalf("configVersion() = %q, want 1.0.0", got)
	}
}
