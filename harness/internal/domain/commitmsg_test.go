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
