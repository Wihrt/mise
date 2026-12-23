package gate

import (
	"testing"
)

// TestGatesReadTheCommit: an exception the disk holds and no commit does covers nothing.
func TestGatesReadTheCommit(t *testing.T) {
	disk := fakeFiles{"top/stack.toml": "[exceptions.tests]\n\"test:a\" = \"why\"\n"}
	exceptions, err := New(committing{nil, fakeFiles{}}, disk, nil, nil).TestExceptions("top", "c0ffee")
	if err != nil || len(exceptions) != 0 {
		t.Errorf("%v, %v", exceptions, err)
	}
	exceptions, err = New(committing{nil, disk}, fakeFiles{}, nil, nil).TestExceptions("top", "c0ffee")
	if err != nil || exceptions["test:a"] != "why" {
		t.Errorf("%v, %v", exceptions, err)
	}
	for _, command := range []string{"ls-tree", "cat-file"} {
		if _, err := New(failing{committing{nil, disk}, command}, fakeFiles{}, nil, nil).TestExceptions("top", "c0ffee"); err == nil {
			t.Errorf("git %s failing: no error", command)
		}
	}
}

// failing fails one git command.
type failing struct {
	then    Git
	command string
}

func (g failing) Run(dir string, args ...string) (int, string) {
	if args[0] == g.command {
		return 128, ""
	}
	return g.then.Run(dir, args...)
}
