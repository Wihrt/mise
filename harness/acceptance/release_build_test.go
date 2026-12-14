package acceptance

import (
	"context"
	"os/exec"
	"strings"
	"testing"
)

// [REL-002]
func TestREL002_UnversionedBinaryReportsDev(t *testing.T) {
	out, err := exec.CommandContext(context.Background(), harness, "version").Output()
	if err != nil {
		t.Fatalf("harness version: %v", err)
	}
	if strings.TrimSpace(string(out)) != "dev" {
		t.Errorf("harness version = %q, want dev", out)
	}
}
