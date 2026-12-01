package app

import "github.com/Wihrt/mise/harness/internal/domain"

// ShellGuard refuses a shell launched to run a string (`bash -c`, `eval`): the
// guards cannot read that string, so the form is refused, not read.
type ShellGuard struct {
	parser CommandParser
}

// NewShellGuard builds the policy.
func NewShellGuard(parser CommandParser) *ShellGuard { return &ShellGuard{parser: parser} }

// Evaluate implements Policy.
func (g *ShellGuard) Evaluate(req domain.Request) domain.Decision {
	if req.Tool != "Bash" {
		return domain.Allowed()
	}
	for _, inv := range g.parser.Parse(req.Command) {
		if domain.RunsShellString(inv) {
			if inv.Unwrap().Name() == "eval" {
				return domain.Denied("eval is refused: the guards cannot read what it runs. Run the command directly, or make it a mise task " +
					"(a task of mise.toml) and run that. `mise activate` is not needed: use `mise exec --` or `mise run`.")
			}
			return domain.Denied("A shell launched to run a string (bash -c, sh -c, eval) is refused: the guards cannot read the string. " +
				"Run the command directly, or make it a mise task (a task of mise.toml) and run that.")
		}
	}
	return domain.Allowed()
}
