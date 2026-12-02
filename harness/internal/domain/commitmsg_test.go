package domain

import (
	"strings"
	"testing"
)

func TestToolingOrDocs(t *testing.T) {
	tests := []struct {
		message string
		want    bool
	}{
		{"chore(tooling): add prek", true},
		{"chore(tooling)!: rework the socle", true},
		{"docs: explain", true},
		{"docs(adr): record", true},
		{"docs(adr)!: record", true},
		{"docs!: breaking text", true},
		{"docs: first line\n\nchore: body is not read", true},
		{"chore(tooling): x\n\nfeat: body", true},
		{"feat: x", false},
		{"fix(tooling): x", false},
		{"chore: x", false},
		{"chore(tooling-extra): x", false},
		{"chore(tool): x", false},
		{"chore(tooling,deps): x", false},
		{"chore (tooling): x", false},
		{"documentation: x", false},
		{"doc: x", false},
		{"docsx: x", false},
		{"docs(): x", false},
		{"docs(a b): x", false},
		{"docs(a(b)): x", false},
		{"Docs: x", false},
		{"CHORE(tooling): x", false},
		{" docs: x", false},
		{"docs:x", false},
		{"docs: ", false},
		{"docs:", false},
		{"feat: x\ndocs: y", false},
		{"\ndocs: x", false},
		{"", false},
	}
	for _, tt := range tests {
		t.Run(strings.ReplaceAll(tt.message, "\n", `\n`), func(t *testing.T) {
			if got := ToolingOrDocs(tt.message); got != tt.want {
				t.Errorf("ToolingOrDocs(%q) = %v, want %v", tt.message, got, tt.want)
			}
		})
	}
}

func TestCommitMessage(t *testing.T) {
	tests := []struct {
		name  string
		words []string
		want  string
		found bool
	}{
		{"-m separate", []string{"git", "commit", "-m", "feat: x"}, "feat: x", true},
		{"-m attached", []string{"git", "commit", "-mfeat: x"}, "feat: x", true},
		{"-am separate", []string{"git", "commit", "-am", "feat: x"}, "feat: x", true},
		{"-am attached", []string{"git", "commit", "-amfeat: x"}, "feat: x", true},
		{"-vm", []string{"git", "commit", "-vm", "feat: x"}, "feat: x", true},
		{"--message", []string{"git", "commit", "--message", "feat: x"}, "feat: x", true},
		{"--message=", []string{"git", "commit", "--message=feat: x"}, "feat: x", true},
		{"first of several", []string{"git", "commit", "-m", "chore(tooling): a", "-m", "second paragraph"}, "chore(tooling): a", true},
		{"option before", []string{"git", "-C", "dir", "commit", "--no-verify", "-m", "x"}, "x", true},
		{"-m after other flags", []string{"git", "commit", "-a", "--amend", "-m", "x"}, "x", true},
		{"-m before a trailing option", []string{"git", "commit", "-m", "x", "--no-edit"}, "x", true},
		{"empty attached value is the next word", []string{"git", "commit", "-m", ""}, "", true},
		{"no message", []string{"git", "commit"}, "", false},
		{"amend alone", []string{"git", "commit", "--amend", "--no-edit"}, "", false},
		{"-F file", []string{"git", "commit", "-F", "msg.txt"}, "", false},
		{"-F with an m in its value", []string{"git", "commit", "-F", "m"}, "", false},
		{"-C stops the cluster", []string{"git", "commit", "-Cm", "x"}, "", false},
		{"-c stops the cluster", []string{"git", "commit", "-cm"}, "", false},
		{"-t stops the cluster", []string{"git", "commit", "-tm", "x"}, "", false},
		{"-S stops the cluster", []string{"git", "commit", "-Sm"}, "", false},
		{"-u stops the cluster", []string{"git", "commit", "-um"}, "", false},
		{"a long option is not -m", []string{"git", "commit", "--amend", "--author", "m"}, "", false},
		{"-m without a value", []string{"git", "commit", "-m"}, "", false},
		{"--message without a value", []string{"git", "commit", "--message"}, "", false},
		{"a flag after -F is not read as the message", []string{"git", "commit", "-F", "f", "-q"}, "", false},
		{"--fixup records fixup!", []string{"git", "commit", "--fixup", "HEAD", "-m", "docs: x"}, "", false},
		{"--fixup=", []string{"git", "commit", "--fixup=HEAD", "-m", "docs: x"}, "", false},
		{"--fixup=amend:", []string{"git", "commit", "--fixup=amend:HEAD"}, "", false},
		{"--squash", []string{"git", "commit", "-m", "docs: x", "--squash", "HEAD"}, "", false},
		{"--squash=", []string{"git", "commit", "--squash=HEAD", "-m", "docs: x"}, "", false},
		{"a message that merely mentions --fixup", []string{"git", "commit", "-m", "docs: explain --fixup"}, "docs: explain --fixup", true},
		{"--fixu", []string{"git", "commit", "--fixu", "HEAD", "-m", "docs: x"}, "", false},
		{"--fix=", []string{"git", "commit", "--fix=HEAD", "-m", "docs: x"}, "", false},
		{"--fixup abbreviated with =", []string{"git", "commit", "--fixu=amend:HEAD"}, "", false},
		{"--squa=", []string{"git", "commit", "--squa=HEAD", "-m", "docs: x"}, "", false},
		{"--sq=", []string{"git", "commit", "--sq=HEAD", "-m", "docs: x"}, "", false},
		{"--squ", []string{"git", "commit", "--squ", "HEAD"}, "", false},
		{"--fi is ambiguous (--file, --fixup) and an error for git", []string{"git", "commit", "--fi=HEAD", "-m", "docs: x"}, "docs: x", true},
		{"--s is ambiguous", []string{"git", "commit", "--s=HEAD", "-m", "docs: x"}, "docs: x", true},
		{"--fil is --file", []string{"git", "commit", "--fil", "msg.txt"}, "", false},
		{"--mes x is --message", []string{"git", "commit", "--mes", "feat: x"}, "feat: x", true},
		{"--mess=x", []string{"git", "commit", "--mess=docs: y"}, "docs: y", true},
		{"--m=x", []string{"git", "commit", "--m=docs: y"}, "docs: y", true},
		{"--me", []string{"git", "commit", "--me", "docs: y"}, "docs: y", true},
		{"--message without value", []string{"git", "commit", "--mes"}, "", false},
		{"--amen without -m", []string{"git", "commit", "--amen", "--no-edit"}, "", false},
		{"--sig is --signoff, not a message", []string{"git", "commit", "--sig", "-m", "docs: x"}, "docs: x", true},
		{"--re is ambiguous", []string{"git", "commit", "--re=x", "-m", "docs: x"}, "docs: x", true},
		{"--reu is --reuse-message", []string{"git", "commit", "--reu=HEAD"}, "", false},
		{"--no-edit", []string{"git", "commit", "--no-edit", "-m", "docs: x"}, "docs: x", true},
		// git reads the options in order (checked with git 2.43): a later --no-message forgets the earlier messages.
		{"--no-message resets", []string{"git", "commit", "-m", "docs: x", "--no-message", "-m", "feat: y"}, "feat: y", true},
		{"--no-message then nothing", []string{"git", "commit", "-m", "docs: x", "--no-message"}, "", false},
		{"--no-mes abbreviated", []string{"git", "commit", "-m", "docs: x", "--no-mes", "--message=feat: y"}, "feat: y", true},
		{"--no-message first is harmless", []string{"git", "commit", "--no-message", "-m", "docs: x"}, "docs: x", true},
		{"the first message after the reset wins", []string{"git", "commit", "-m", "a: 1", "--no-message", "-m", "docs: b", "-m", "feat: c"}, "docs: b", true},
		{"an unreadable first message stays unreadable", []string{"git", "commit", "-m", "$MSG", "-m", "docs: x"}, "", false},
		{"--no-fixup cancels --fixup", []string{"git", "commit", "--fixup", "HEAD", "--no-fixup", "-m", "docs: z"}, "docs: z", true},
		{"--no-squash cancels --squash", []string{"git", "commit", "--squash=HEAD", "--no-squash", "-m", "docs: w"}, "docs: w", true},
		{"--fixup again after --no-fixup", []string{"git", "commit", "--fixup", "HEAD", "--no-fixup", "--fixup", "HEAD~1", "-m", "docs: q"}, "", false},
		{"--no-fixup before --fixup does nothing", []string{"git", "commit", "--no-fixup", "--fixup", "HEAD~1", "-m", "docs: q"}, "", false},
		{"--no-squash does not cancel --fixup", []string{"git", "commit", "--fixup", "HEAD", "--no-squash", "-m", "docs: q"}, "", false},
		{"--no-fixup does not cancel --squash", []string{"git", "commit", "--squash", "HEAD", "--no-fixup", "-m", "docs: q"}, "", false},
		// the value of -m is a word of the message, not an option (git records the subject `--no-message`)
		{"-m --no-message -m", []string{"git", "commit", "-m", "--no-message", "-m", "docs: y"}, "--no-message", true},
		{"--message --no-message", []string{"git", "commit", "--message", "--no-message", "-m", "docs: y"}, "--no-message", true},
		{"-m x -m --no-message", []string{"git", "commit", "-m", "docs: x", "-m", "--no-message"}, "docs: x", true},
		{"-m x --message --fixup=HEAD", []string{"git", "commit", "-m", "docs: x", "--message", "--fixup=HEAD"}, "docs: x", true},
		{"-m --fixup HEAD is a message", []string{"git", "commit", "-m", "--fixup", "-m", "docs: y"}, "--fixup", true},
		{"-am --no-message", []string{"git", "commit", "-am", "--no-message", "-m", "docs: y"}, "--no-message", true},
		{"--message=--no-message", []string{"git", "commit", "--message=--no-message", "-m", "docs: y"}, "--no-message", true},
		{"no arguments", []string{"git"}, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, found := CommitMessage(Invocation{Words: tt.words})
			if got != tt.want || found != tt.found {
				t.Errorf("CommitMessage = %q, %v; want %q, %v", got, found, tt.want, tt.found)
			}
		})
	}
}

func TestCommitMessageHeredocAndShellText(t *testing.T) {
	heredoc := func(open, body, close string) string {
		return "$(cat \\\n\t<<" + open + "\n" + body + "\n" + close + "\n)"
	}
	tests := []struct {
		name  string
		msg   string
		want  string
		found bool
	}{
		{"quoted tag", heredoc("'EOF'", "chore(tooling): x\n\nbody", "EOF"), "chore(tooling): x\n\nbody", true},
		{"double quoted tag", heredoc(`"EOF"`, "docs: x", "EOF"), "docs: x", true},
		{"bare tag", heredoc("EOF", "docs: x", "EOF"), "docs: x", true},
		{"dash strips the leading tabs of the first line", heredoc("-EOF", "\t\tchore(tooling): x\n\tbody", "\tEOF"), "chore(tooling): x\n\tbody", true},
		{"dash with a quoted tag", heredoc("-'MSG'", "\tdocs: x", "\tMSG"), "docs: x", true},
		{"another tag name", heredoc("'COMMIT_MSG'", "docs: x", "COMMIT_MSG"), "docs: x", true},
		{"cat on one line", "$(cat <<'EOF'\ndocs: x\nEOF\n)", "docs: x", true},
		{"no newline before the parenthesis", "$(cat <<'EOF'\ndocs: x\nEOF)", "docs: x", true},
		{"a body that is only the header", heredoc("EOF", "feat: x", "EOF"), "feat: x", true},
		{"the tag must close", "$(cat <<'EOF'\ndocs: x\nOTHER\n)", "", false},
		{"another command in the substitution", "$(cat <<'EOF'\ndocs: x\nEOF\n; rm -rf x)", "", false},
		{"other program than cat", "$(printf <<'EOF'\ndocs: x\nEOF\n)", "", false},
		{"cat of a file", "$(cat msg.txt)", "", false},
		{"cat prefix of another program", "$(catx <<'EOF'\ndocs: x\nEOF\n)", "", false},
		{"backticks", "`cat msg.txt`", "", false},
		{"a variable", "$MSG", "", false},
		{"a braced variable", "${MSG}", "", false},
		{"text after the substitution", "$(cat <<'EOF'\ndocs: x\nEOF\n) and more", "", false},
		{"plain text with a dollar later", "docs: costs $5", "docs: costs $5", true},
		{"plain text", "feat: x", "feat: x", true},
		{"mismatched quotes in the tag", "$(cat <<'EOF\"\ndocs: x\nEOF\n)", "", false},
	}
	for _, tt := range tests {
		for _, form := range []string{"-m", "--message", "--message=", "-am", "-mglued"} {
			t.Run(tt.name+" "+form, func(t *testing.T) {
				var words []string
				switch form {
				case "--message=":
					words = []string{"git", "commit", "--message=" + tt.msg}
				case "-mglued":
					words = []string{"git", "commit", "-m" + tt.msg}
				default:
					words = []string{"git", "commit", form, tt.msg}
				}
				got, found := CommitMessage(Invocation{Words: words})
				if got != tt.want || found != tt.found {
					t.Errorf("CommitMessage = %q, %v; want %q, %v", got, found, tt.want, tt.found)
				}
			})
		}
	}
}

func TestLongOption(t *testing.T) {
	// git resolves a long option as parse-options does: the exact name wins, else the only option
	// that starts with the text; the commit options that start with f are file and fixup, with s
	// short, signoff, squash and status, so --fix and --sq are the shortest forms of fixup and squash.
	tests := []struct {
		arg   string
		name  string
		value string
		has   bool
		ok    bool
	}{
		{"--message", "message", "", false, true},
		{"--message=x y", "message", "x y", true, true},
		{"--mes=x", "message", "x", true, true},
		{"--fixup=HEAD", "fixup", "HEAD", true, true},
		{"--fix", "fixup", "", false, true},
		{"--fixu", "fixup", "", false, true},
		{"--fi", "", "", false, false},
		{"--fil", "file", "", false, true},
		{"--sq", "squash", "", false, true},
		{"--sh", "short", "", false, true},
		{"--si", "signoff", "", false, true},
		{"--st", "status", "", false, true},
		{"--s", "", "", false, false},
		{"--no-edit", "no-edit", "", false, true},
		{"--no-ed", "no-edit", "", false, true},
		{"--no", "", "", false, false},
		{"--no-verify", "no-verify", "", false, true},
		{"--verify", "verify", "", false, true},
		{"--ver", "", "", false, false},
		{"--amen", "amend", "", false, true},
		{"--unknown", "", "", false, false},
		{"--", "", "", false, false},
		{"-m", "", "", false, false},
		{"msg", "", "", false, false},
		{"--=x", "", "", false, false},
	}
	for _, tt := range tests {
		name, value, has, ok := longOption(tt.arg)
		if name != tt.name || value != tt.value || has != tt.has || ok != tt.ok {
			t.Errorf("longOption(%q) = %q, %q, %v, %v; want %q, %q, %v, %v", tt.arg, name, value, has, ok, tt.name, tt.value, tt.has, tt.ok)
		}
	}
}

func TestCommitLongOptionsAreGits(t *testing.T) {
	seen := map[string]bool{}
	for _, o := range commitLongOptions {
		if seen[o] {
			t.Errorf("%s is listed twice", o)
		}
		seen[o] = true
	}
	for _, o := range []string{"message", "no-message", "fixup", "no-fixup", "squash", "no-squash", "no-verify", "verify", "allow-empty", "no-allow-empty"} {
		if !seen[o] {
			t.Errorf("%s is missing", o)
		}
	}
	if seen["no-trailer"] {
		t.Error("git 2.43 has no --no-trailer")
	}
}
