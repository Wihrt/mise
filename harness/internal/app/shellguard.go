package app

import "github.com/Wihrt/mise/harness/internal/domain"

// ShellGuard refuses a shell launched to run a string (`bash -c`, `eval`): the
// guards cannot read that string, so the form is refused, not read.
type ShellGuard struct {
	parser CommandParser
}

// NewShellGuard builds the policy.
func NewShellGuard(parser CommandParser) *ShellGuard { return &ShellGuard{parser: parser} }

// first is the sentence every refusal starts with: what is refused, and the two ways out.
const first = "A shell launched to run a string (bash -c, sh -c, eval, a script piped to sh) is refused: the guards cannot read it. " +
	"Run the command directly, or make it a mise task (a task of mise.toml) and run that. "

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
	for _, inv := range g.parser.Parse(req.Command) {
		if kind, found := domain.ShellRefusal(inv); found {
			return domain.Denied(first + hints[kind])
		}
	}
	return domain.Allowed()
}
