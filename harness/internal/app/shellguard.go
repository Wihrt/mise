package app

import (
	"strings"

	"github.com/Wihrt/mise/harness/internal/domain"
)

// ShellGuard refuses a shell launched to run a string it cannot read (`eval`, a launcher's `bash -c`);
// the string of a shell called directly is read by the parser, and asked about when it cannot be.
type ShellGuard struct {
	parser CommandParser
}

// NewShellGuard builds the policy.
func NewShellGuard(parser CommandParser) *ShellGuard { return &ShellGuard{parser: parser} }

// first is the sentence every refusal starts with: what is refused, and the two ways out.
const first = "A shell launched to run a string (bash -c, sh -c, eval, a script piped to sh) is refused: the guards cannot read it. Run the command directly, or make it a mise task (a task of mise.toml) and run that. "

// hints say, for each form of launch, what to do instead.
var hints = map[domain.ShellKind]string{
	domain.KindString:    "",
	domain.KindEval:      "eval has no replacement: `mise activate` is not needed, use `mise exec -- CMD` or `mise run TASK`.",
	domain.KindUser:      "To run as another user without a shell: `runuser -u USER -- CMD` or `sudo -u USER CMD`.",
	domain.KindSudoShell: "Run the command as that user: `sudo -u USER CMD`.",
	domain.KindFlock:     "Give flock the command itself: `flock FILE CMD ARGS`.",
	domain.KindLoop:      "Give xargs or find the command itself, or write a mise task that loops.",
	domain.KindBare:      "An interactive shell is not available to an agent: run the command itself through the launcher.",
	domain.KindPipe:      "Download the script to a file, read it, then run `bash FILE`.",
}

// Evaluate implements Policy.
func (g *ShellGuard) Evaluate(req domain.Request) domain.Decision {
	if req.Tool != "Bash" {
		return domain.Allowed()
	}
	var asked domain.Decision
	for _, inv := range g.parser.Parse(req.Command) {
		kind, found := domain.ShellRefusal(inv)
		if !found {
			continue
		}
		if _, direct := domain.ShellString(inv); direct && kind == domain.KindString {
			if asked.Verdict != domain.Ask {
				asked = domain.Asked("The guards cannot read the string this shell would run (it is computed or comes from the environment): " + strings.Join(inv.Words, " ") + ". Confirm, or run the command directly.")
			}
			continue
		}
		return domain.Denied(first + hints[kind])
	}
	if asked.Verdict == domain.Ask {
		return asked
	}
	return domain.Allowed()
}
