package acceptance

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBYP001_GitHookBypassFormsAreRefused(t *testing.T) {
	dir := t.TempDir()
	refused := []string{
		`git commit --no-verify -m x`,
		`git commit -nm x`,
		`git push --no-verify`,
		`git -c core.hooksPath=/dev/null commit -m x`,
		`git -c CORE.HOOKSPATH=x push`,
		`git -c include.path=x commit`,
		`git -c includeIf.gitdir:x.path=y commit`,
		`git config core.hooksPath /tmp`,
		`git config --global core.hooksPath x`,
		`GIT_CONFIG_COUNT=1 git commit -m x`,
		`env GIT_CONFIG_PARAMETERS=x git push`,
		`cd x && git commit --no-verify`,
		`sudo git push --no-verify`,
		`git merge --no-verify x`,
		`git rebase --no-verify main`,
		`SKIP=lint-go git commit -m x`,
		`HUSKY=0 git push`,
		`git config alias.ci "commit --no-verify"`,
		`git -c alias.ci="commit -n" ci -m x`,
		`prek uninstall`,
	}
	for _, command := range refused {
		t.Run("refused: "+command, func(t *testing.T) {
			code, out, errOut := hookRun(t, dir, "git-bypass-guard", bashInput(t, dir, command))
			all := out + errOut
			if got := decision(code, out); got != "deny" {
				t.Fatalf("decision %q, want deny:\n%s", got, all)
			}
			if !strings.Contains(all, `"permissionDecision":"deny"`) {
				t.Errorf("output lacks \"permissionDecision\":\"deny\":\n%s", all)
			}
			var parsed struct {
				HookSpecificOutput struct {
					Reason string `json:"permissionDecisionReason"`
				} `json:"hookSpecificOutput"`
			}
			if err := json.Unmarshal([]byte(out), &parsed); err != nil || strings.TrimSpace(parsed.HookSpecificOutput.Reason) == "" {
				t.Errorf("no refusal reason in output (err %v):\n%s", err, all)
			}
		})
	}
}

func TestBYP002_LegitimateGitUsagePasses(t *testing.T) {
	dir := t.TempDir()
	allowed := []string{
		`git commit -m x`,
		`git push`,
		`git push -n`,
		`git config --get core.hooksPath`,
		`git config -l`,
		`git -c user.name=x commit -m x`,
		`git log --no-verify-signatures`,
		`grep -- --no-verify file`,
		`git commit -m "doc: --no-verify est refusé"`,
		`git config alias.st status`,
		`prek run --all-files`,
		`SKIP=x mise run lint`,
	}
	for _, command := range allowed {
		t.Run("allowed: "+command, func(t *testing.T) {
			code, out, errOut := hookRun(t, dir, "git-bypass-guard", bashInput(t, dir, command))
			if code != 0 || out != "" {
				t.Errorf("code %d, stdout %q, stderr %q; want code 0 and empty output", code, out, errOut)
			}
		})
	}
}

func TestBYP003_HookIsWiredInSettings(t *testing.T) {
	var settings struct {
		Hooks struct {
			PreToolUse []struct {
				Matcher string `json:"matcher"`
				Hooks   []struct {
					Command string `json:"command"`
				} `json:"hooks"`
			} `json:"PreToolUse"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal([]byte(read(t, "../../claude/settings.json")), &settings); err != nil {
		t.Fatal(err)
	}
	for _, entry := range settings.Hooks.PreToolUse {
		if entry.Matcher != "Bash" {
			continue
		}
		for _, h := range entry.Hooks {
			if h.Command == "~/.local/bin/harness hook git-bypass-guard" {
				return
			}
		}
	}
	t.Error("no PreToolUse entry with matcher Bash runs ~/.local/bin/harness hook git-bypass-guard")
}
