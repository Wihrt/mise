package acceptance

import "testing"

// [FAB-022] the tests that mount their own Fabro server ignore the server of the caller.
func TestFAB022_TestsMountingAServerIgnoreTheCallersFabroConfig(t *testing.T) {
	r := fabroRoot(t)
	env := []string{"FABRO_CONFIG=" + t.TempDir() + "/settings.toml"}
	code, out, errOut := runBoth(t, r, env, "mise", "run", "test:go", "--", "-run", "FAB009", "./acceptance/")
	if code != 0 {
		t.Errorf("mise run test:go -- -run FAB009: exit %d, want 0:\n%s%s", code, out, errOut)
	}
}
