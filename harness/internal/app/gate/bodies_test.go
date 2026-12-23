package gate

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// change is one file of the range a fake git answers: its two versions, "" where it does not exist.
type change struct{ path, before, after, mode string }

// bodiesGit answers git for a range from "base" to "head" that changes the files. fail names a command that fails.
type bodiesGit struct {
	changes []change
	fail    string
	// head are the files HEAD holds, asked one by one.
	head []string
}

func (g bodiesGit) Run(_ string, args ...string) (int, string) {
	line := strings.Join(args, " ")
	if g.fail != "" && strings.Contains(line, g.fail) {
		return 128, ""
	}
	switch {
	case strings.Contains(line, "--show-toplevel"):
		return 0, "top\n"
	case args[0] == "rev-parse":
		return 0, "head\n"
	case args[0] == "merge-base":
		return 0, "base\n"
	case strings.Contains(line, "--raw"):
		var list strings.Builder
		for _, c := range g.changes {
			status, mode := "M", c.mode
			switch {
			case c.before == "":
				status = "A"
			case c.after == "":
				status = "D"
			}
			switch {
			case status == "D":
				mode = "000000"
			case mode == "":
				mode = "100644"
			}
			list.WriteString(":100644 " + mode + " a b " + status + "\x00" + c.path + "\x00")
		}
		return 0, list.String()
	case args[0] == "cat-file" && args[1] == "-e":
		if slices.Contains(g.head, strings.TrimPrefix(args[2], "HEAD:")) {
			return 0, ""
		}
		return 128, ""
	case args[0] == "cat-file":
		commit, file, _ := strings.Cut(args[2], ":")
		for _, c := range g.changes {
			if c.path == file {
				if commit == "base" {
					return 0, c.before
				}
				return 0, c.after
			}
		}
		return 128, ""
	}
	return 0, ""
}

// fakeGo is a go toolchain: what compiles is told by the statement an overlay holds, and the tests are red when the
// statement is one of killed.
type fakeGo struct {
	excluded             bool
	broken               []string // statements that do not compile; "" is the package as it is
	killed               []string // statements the tests detect; "" is the baseline
	compilesErr, testErr error
	overlayErr           error
	// statement is the one of each overlay, by name.
	statement []string
	removed   int
	timeouts  []time.Duration
	seen      []string
	// flaky are the tests that pass as they are once only; asIs counts those runs.
	flaky bool
	asIs  int
}

func (f *fakeGo) Compiles(dir, file string) (bool, error) {
	f.seen = append(f.seen, dir+" "+file)
	return !f.excluded, f.compilesErr
}

func (f *fakeGo) Overlay(path, source string) (string, func(), error) {
	_, after, _ := strings.Cut(source, "if true {\n")
	statement, _, _ := strings.Cut(after, "\n}\n")
	f.statement = append(f.statement, statement)
	f.seen = append(f.seen, path)
	return strings.Repeat("o", len(f.statement)), func() { f.removed++ }, f.overlayErr
}

func (f *fakeGo) of(overlay string) string {
	if overlay == "" {
		return ""
	}
	return f.statement[len(overlay)-1]
}

func (f *fakeGo) Build(_, _, overlay string) bool { return !slices.Contains(f.broken, f.of(overlay)) }

func (f *fakeGo) Test(dir, pkg, overlay string, timeout time.Duration) (bool, error) {
	f.seen = append(f.seen, dir+" "+pkg)
	f.timeouts = append(f.timeouts, timeout)
	if overlay == "" {
		f.asIs++
		if f.flaky && f.asIs > 1 {
			return false, nil
		}
	}
	return !slices.Contains(f.killed, f.of(overlay)), f.testErr
}

const (
	readySrc  = "package m\n\nfunc Ready() bool { return true }\n"
	goMod     = "module m\n"
	readyLine = "BODY SURVIVED ready.go:3 Ready"
)

func ready() bodiesGit { return bodiesGit{changes: []change{{path: "ready.go", after: readySrc}}} }

func bodies(git Git, files fakeFiles, tool GoTool) ([]string, bool, error) {
	return New(git, files, nil, nil).Bodies(BodiesOptions{Repo: "top", Base: "base"}, tool)
}

func wantBodies(t *testing.T, lines []string, ok bool, err error, wantOK bool, want ...string) {
	t.Helper()
	if err != nil || ok != wantOK || !slices.Equal(lines, want) {
		t.Errorf("ok %t, err %v, lines %q; want ok %t, lines %q", ok, err, lines, wantOK, want)
	}
}

func TestJudgeBodySurvived(t *testing.T) {
	tool := &fakeGo{}
	lines, ok, err := bodies(ready(), fakeFiles{"top/go.mod": goMod}, tool)
	wantBodies(t, lines, ok, err, false, readyLine)
	// The baseline, then the zero value and the value set; every overlay is gone.
	if len(tool.timeouts) != 3 || tool.removed != 2 {
		t.Errorf("%d runs, %d overlays removed", len(tool.timeouts), tool.removed)
	}
}

func TestJudgeBodyKilledByOne(t *testing.T) {
	tool := &fakeGo{killed: []string{"return *new(bool)"}}
	lines, ok, err := bodies(ready(), fakeFiles{"top/go.mod": goMod}, tool)
	wantBodies(t, lines, ok, err, true)
	// The baseline, the replacement seen, then the tests as they are once more.
	if len(tool.timeouts) != 3 || tool.removed != 1 {
		t.Errorf("%d runs, %d overlays removed: the first detection is enough", len(tool.timeouts), tool.removed)
	}
}

func TestJudgeBodyTimeout(t *testing.T) {
	// A replacement that loops fails its run; it gets ten times what the tests take, ten seconds at least.
	tool := &fakeGo{killed: []string{"return true"}}
	lines, ok, err := bodies(ready(), fakeFiles{"top/go.mod": goMod}, tool)
	wantBodies(t, lines, ok, err, true)
	if want := []time.Duration{baselineTimeout, minTimeout, minTimeout, baselineTimeout}; !slices.Equal(tool.timeouts, want) {
		t.Errorf("timeouts %v, want %v", tool.timeouts, want)
	}
	if baselineTimeout != 11*time.Minute {
		t.Errorf("the tests as they are get %v", baselineTimeout)
	}
	if got := timeoutFor(3 * time.Second); got != 30*time.Second {
		t.Errorf("timeout %v", got)
	}
}

func TestJudgeBodyInAModuleBelow(t *testing.T) {
	git := bodiesGit{changes: []change{{path: "svc/pkg/a.go", after: readySrc}}}
	tool := &fakeGo{}
	lines, ok, err := bodies(git, fakeFiles{"top/go.mod": goMod, "top/svc/go.mod": goMod}, tool)
	wantBodies(t, lines, ok, err, false, "BODY SURVIVED svc/pkg/a.go:3 Ready")
	if tool.seen[0] != "top/svc pkg/a.go" || tool.seen[1] != "top/svc ./pkg" || tool.seen[2] != "top/svc/pkg/a.go" {
		t.Errorf("seen %q", tool.seen)
	}
}

func TestJudgeBodyTestsThatDoNotPassTwice(t *testing.T) {
	for pkg, file := range map[string]string{".": "ready.go", "svc/pkg": "svc/pkg/a.go"} {
		git := bodiesGit{changes: []change{{path: file, after: readySrc}}}
		tool := &fakeGo{killed: []string{"return true"}, flaky: true}
		_, ok, err := bodies(git, fakeFiles{"top/go.mod": goMod}, tool)
		if want := "the tests of " + pkg + " do not pass twice: what they said of the replacements proves nothing"; ok || err == nil || err.Error() != want {
			t.Errorf("%s: ok %t, err %v", file, ok, err)
		}
	}
	// Nothing detected: the second run would prove nothing more.
	tool := &fakeGo{flaky: true}
	lines, ok, err := bodies(ready(), fakeFiles{"top/go.mod": goMod}, tool)
	wantBodies(t, lines, ok, err, false, readyLine)
}

func TestJudgeBodyVendored(t *testing.T) {
	git := bodiesGit{
		changes: []change{
			{path: "vendor/a/a.go", after: readySrc},
			{path: "vendor/a/b.go", after: "not even Go"},
			{path: "svc/vendor/c.go", after: readySrc, mode: "120000"},
		},
		head: []string{"go.mod", "vendor/modules.txt", "svc/go.mod", "svc/vendor/modules.txt"},
	}
	lines, ok, err := bodies(git, fakeFiles{}, nil)
	wantBodies(t, lines, ok, err, true, "VENDORED svc/vendor: 1 files not judged", "VENDORED vendor: 2 files not judged")
}

func TestJudgeBodyInAFolderOnlyNamedVendor(t *testing.T) {
	for name, head := range map[string][]string{
		"no modules.txt": {"go.mod"},
		"no go.mod":      {"vendor/modules.txt"},
		"another module": {"go.mod", "x/vendor/modules.txt"},
	} {
		git := bodiesGit{changes: []change{{path: "vendor/a.go", after: readySrc}}, head: head}
		lines, ok, err := bodies(git, fakeFiles{"top/go.mod": goMod}, &fakeGo{})
		if err != nil || ok || !slices.Equal(lines, []string{"BODY SURVIVED vendor/a.go:3 Ready"}) {
			t.Errorf("%s: ok %t, err %v, lines %q", name, ok, err, lines)
		}
	}
}

func TestJudgeBodyMovedOutOfAVendoredFile(t *testing.T) {
	// What a vendored file held is no earlier text of the code of the repository.
	git := bodiesGit{
		changes: []change{{path: "vendor/new.go", after: readySrc}, {path: "vendor/old.go", before: readySrc}},
		head:    []string{"go.mod", "vendor/modules.txt"},
	}
	lines, ok, err := bodies(git, fakeFiles{}, nil)
	wantBodies(t, lines, ok, err, true, "VENDORED vendor: 1 files not judged")
}

func TestJudgeBodyNotJudged(t *testing.T) {
	const notJudged = "BODY NOT JUDGED ready.go:3 Ready: "
	for name, c := range map[string]struct {
		files fakeFiles
		tool  *fakeGo
		why   string
	}{
		"no module":  {fakeFiles{}, &fakeGo{}, "no go.mod above the file"},
		"excluded":   {fakeFiles{"top/go.mod": goMod}, &fakeGo{excluded: true}, "no build here compiles the file"},
		"none":       {fakeFiles{"top/go.mod": goMod}, &fakeGo{broken: []string{"return *new(bool)", "return true"}}, "no replacement compiles"},
		"zero alone": {fakeFiles{"top/go.mod": goMod}, &fakeGo{broken: []string{"return true"}}, "only the zero value compiles and the body is a return"},
	} {
		t.Run(name, func(t *testing.T) {
			lines, ok, err := bodies(ready(), c.files, c.tool)
			wantBodies(t, lines, ok, err, false, notJudged+c.why)
		})
	}
}

func TestJudgeBodyZeroAloneOfALongerBodySurvived(t *testing.T) {
	src := "package m\n\nfunc Ready() bool { println(); return true }\n"
	git := bodiesGit{changes: []change{{path: "ready.go", after: src}}}
	lines, ok, err := bodies(git, fakeFiles{"top/go.mod": goMod}, &fakeGo{broken: []string{"return true"}})
	wantBodies(t, lines, ok, err, false, readyLine)
	// The value set alone compiling says enough.
	lines, ok, err = bodies(ready(), fakeFiles{"top/go.mod": goMod}, &fakeGo{broken: []string{"return *new(bool)"}})
	wantBodies(t, lines, ok, err, false, readyLine)
}

func TestJudgeBodyExcepted(t *testing.T) {
	stack := func(reason string) fakeFiles {
		return fakeFiles{"top/go.mod": goMod, "top/stack.toml": "[exceptions.bodies]\n\"ready.go Ready\" = \"" + reason + "\"\n"}
	}
	lines, ok, err := bodies(ready(), stack("generated"), &fakeGo{excluded: true})
	wantBodies(t, lines, ok, err, true, "EXCEPTION ready.go Ready generated")
	lines, ok, err = bodies(ready(), stack(" "), &fakeGo{excluded: true})
	wantBodies(t, lines, ok, err, false, "BODY NOT JUDGED ready.go:3 Ready: no build here compiles the file")
	// An exception is for a function the gate cannot judge: here it covers nothing.
	lines, ok, err = bodies(ready(), stack("x"), &fakeGo{})
	wantBodies(t, lines, ok, err, false, readyLine, "STALE EXCEPTION ready.go Ready")
	lines, ok, err = bodies(ready(), stack("x"), &fakeGo{killed: []string{"return true"}})
	wantBodies(t, lines, ok, err, false, "STALE EXCEPTION ready.go Ready")
}

func TestJudgeBodyStaleException(t *testing.T) {
	stack := "[exceptions.bodies]\n\"old.go Kept\" = \"r\"\n\"old.go Gone\" = \"r\"\n\"none.go F\" = \"r\"\n\"bad.go F\" = \"r\"\n\"nospace\" = \"r\"\n"
	files := fakeFiles{"top/stack.toml": stack, "top/old.go": "package m\n\nfunc Kept() {}\n", "top/bad.go": "nope"}
	// Nothing changed: no go toolchain is needed, and a function left as it is keeps its exception.
	lines, ok, err := bodies(bodiesGit{}, files, nil)
	wantBodies(t, lines, ok, err, false, "STALE EXCEPTION bad.go F", "STALE EXCEPTION none.go F", "STALE EXCEPTION nospace",
		"STALE EXCEPTION old.go Gone")
}

func TestJudgeBodyOnlyChangedProductionFunctions(t *testing.T) {
	git := bodiesGit{changes: []change{
		{path: "a_test.go", after: readySrc},
		{path: "tests/a.go", after: readySrc},
		{path: "README.md", after: "x"},
		{path: "gone.go", before: readySrc},
		{path: "moved.go", after: readySrc},
		{path: "kept.go", before: readySrc, after: "package m\n\n// Ready.\nfunc Ready() bool { return true }\n"},
	}}
	git.changes[3].before = "package m\n\nfunc Ready() bool { return true }\n"
	lines, ok, err := bodies(git, fakeFiles{}, nil)
	wantBodies(t, lines, ok, err, true)
}

func TestJudgeBodyMovedOutOfADeletedFile(t *testing.T) {
	git := bodiesGit{changes: []change{{path: "new.go", after: readySrc}, {path: "old.go", before: readySrc}}}
	lines, ok, err := bodies(git, fakeFiles{}, nil)
	wantBodies(t, lines, ok, err, true)
}

func TestJudgeBodyEmptyBody(t *testing.T) {
	// Nothing to see: no toolchain is needed, and no exception covers anything.
	src := "package m\n\ntype T struct{}\n\nfunc (T) Marker() {}\n"
	git := bodiesGit{changes: []change{{path: "a.go", after: src}}}
	lines, ok, err := bodies(git, fakeFiles{}, nil)
	wantBodies(t, lines, ok, err, true)
	stack := fakeFiles{"top/stack.toml": "[exceptions.bodies]\n\"a.go T.Marker\" = \"r\"\n"}
	lines, ok, err = bodies(git, stack, nil)
	wantBodies(t, lines, ok, err, false, "STALE EXCEPTION a.go T.Marker")
}

func TestJudgeBodyWithABaseThatIsNotGo(t *testing.T) {
	git := bodiesGit{changes: []change{{path: "ready.go", before: "nope", after: readySrc}}}
	lines, ok, err := bodies(git, fakeFiles{"top/go.mod": goMod}, &fakeGo{})
	wantBodies(t, lines, ok, err, false, readyLine)
}

func TestJudgeBodyRedBaseline(t *testing.T) {
	boom := errors.New("boom")
	mod := fakeFiles{"top/go.mod": goMod}
	for name, c := range map[string]struct {
		git   Git
		files fakeFiles
		tool  *fakeGo
		want  string
	}{
		"red":         {ready(), mod, &fakeGo{killed: []string{""}}, "the tests of . fail without any replacement"},
		"no build":    {ready(), mod, &fakeGo{broken: []string{""}}, ". does not build without any replacement"},
		"go list":     {ready(), mod, &fakeGo{compilesErr: boom}, "boom"},
		"go test":     {ready(), mod, &fakeGo{testErr: boom}, "boom"},
		"overlay":     {ready(), mod, &fakeGo{overlayErr: boom}, "boom"},
		"no top":      {bodiesGit{fail: "--show-toplevel"}, mod, nil, "git rev-parse --show-toplevel failed"},
		"no diff":     {bodiesGit{fail: "--raw"}, mod, nil, "failed with exit 128"},
		"head not Go": {bodiesGit{changes: []change{{path: "a.go", after: "nope"}}}, mod, nil, "a.go:1:1"},
		"link":        {bodiesGit{changes: []change{{path: "a.go", after: "x.txt", mode: "120000"}}}, mod, nil, "a.go is a symbolic link"},
		"stack.toml":  {ready(), fakeFiles{"top/stack.toml": "["}, nil, "stack.toml"},
	} {
		t.Run(name, func(t *testing.T) {
			_, ok, err := bodies(c.git, c.files, c.tool)
			if ok || err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("ok %t, err %v, want %q", ok, err, c.want)
			}
		})
	}
}

func TestJudgeBodyNamesThePackageFromTheTop(t *testing.T) {
	git := bodiesGit{changes: []change{{path: "svc/pkg/a.go", after: readySrc}}}
	_, _, err := bodies(git, fakeFiles{"top/svc/go.mod": goMod}, &fakeGo{killed: []string{""}})
	if err == nil || err.Error() != "the tests of svc/pkg fail without any replacement" {
		t.Errorf("err %v", err)
	}
}

func TestJudgeBodyBaselineOncePerPackage(t *testing.T) {
	src := "package m\n\nfunc A() { println() }\n\nfunc B() { println() }\n"
	git := bodiesGit{changes: []change{{path: "a.go", after: src}}}
	tool := &fakeGo{}
	lines, ok, err := bodies(git, fakeFiles{"top/go.mod": goMod}, tool)
	wantBodies(t, lines, ok, err, false, "BODY SURVIVED a.go:3 A", "BODY SURVIVED a.go:5 B")
	if len(tool.timeouts) != 3 {
		t.Errorf("%d runs, want one baseline and one per function", len(tool.timeouts))
	}
}
