package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunBarrierRefusesAnythingButPolicyForOpencode(t *testing.T) {
	for _, args := range [][]string{{}, {"run"}, {"policy"}, {"policy", "--agent", "other"}, {"policy", "--bogus"}} {
		var out, errOut bytes.Buffer
		if code := runBarrier(args, &out, &errOut, func(string) string { return "/h" }); code != 2 || out.Len() != 0 || !strings.Contains(errOut.String(), "usage") {
			t.Errorf("runBarrier(%v) = %d, stdout %q, stderr %q; want 2, usage on stderr", args, code, out.String(), errOut.String())
		}
	}
}
