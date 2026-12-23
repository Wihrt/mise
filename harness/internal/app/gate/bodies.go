package gate

import (
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	apprules "github.com/Wihrt/mise/harness/internal/app/rules"
	"github.com/Wihrt/mise/harness/internal/domain/coverage"
	"github.com/Wihrt/mise/harness/internal/domain/gofunc"
	"github.com/Wihrt/mise/harness/internal/domain/rules"
)

// GoTool is the go toolchain, run in the folder of a module. A package is `.` or `./<folder>`, an overlay the name
// Overlay gave, "" for none.
type GoTool interface {
	// Compiles says whether a build of its package takes the file.
	Compiles(dir, file string) (bool, error)
	// Overlay writes, outside the repository, what replaces the file at path; remove takes it away.
	Overlay(path, source string) (overlay string, remove func(), err error)
	Build(dir, pkg, overlay string) bool
	// Test runs the tests of the package: passed is false when they are red, or still running after the timeout.
	Test(dir, pkg, overlay string, timeout time.Duration) (passed bool, err error)
}

const (
	// baselineTimeout bounds the tests as they are: past it, they do not pass.
	baselineTimeout = 11 * time.Minute
	// minTimeout and timeoutFactor say how long the tests of a replacement may take, after those as they are.
	minTimeout    = 10 * time.Second
	timeoutFactor = 10
)

func timeoutFor(baseline time.Duration) time.Duration { return max(timeoutFactor*baseline, minTimeout) }

// BodiesOptions are the arguments of one bodies gate run.
type BodiesOptions struct{ Repo, Base string }

// bodiesRun is one run of the bodies gate.
type bodiesRun struct {
	*run
	tool GoTool
	// top is the root of the repository.
	top string
	// sources are the files of HEAD that hold the changed functions.
	sources map[string]string
	// vendored counts, by vendor folder, the changed files that are not judged.
	vendored map[string]int
	// detected are the packages whose tests saw a replacement, by name.
	detected map[string]packageOf
	// timeouts are those of the packages whose tests passed as they are, by module folder and package.
	timeouts map[string]time.Duration
}

// packageOf is a package: the folder of its module, and itself from there.
type packageOf struct{ dir, pkg string }

// Bodies judges the production functions that HEAD changes since base: each one is cut short, and the tests of its
// package have to see it. It returns its lines and whether it refuses nothing; an error when it cannot conclude.
func (g *Gate) Bodies(o BodiesOptions, tool GoTool) ([]string, bool, error) {
	repo := g.files.Resolve(o.Repo)
	code, top := g.git.Run(repo, "rev-parse", "--show-toplevel")
	if code != 0 {
		return nil, false, errors.New("git rev-parse --show-toplevel failed")
	}
	r := &bodiesRun{run: &run{g: g}, tool: tool, top: strings.TrimSpace(top), sources: map[string]string{},
		vendored: map[string]int{}, detected: map[string]packageOf{}, timeouts: map[string]time.Duration{}}
	changed, err := r.changed(repo, o.Base)
	if err != nil {
		return nil, false, err
	}
	declared, err := r.declared(repo)
	if err != nil {
		return nil, false, err
	}
	lines, ok, err := r.judgeEach(changed, declared.Bodies)
	if err == nil {
		err = r.again()
	}
	if err != nil {
		return nil, false, err
	}
	return append(r.notJudged(), lines...), ok, nil
}

// again runs once more, as they are, the tests of the packages that saw a replacement: tests that do not pass twice,
// whatever the reason, would have failed without it.
func (r *bodiesRun) again() error {
	for _, name := range slices.Sorted(maps.Keys(r.detected)) {
		p := r.detected[name]
		passed, err := r.tool.Test(p.dir, p.pkg, "", baselineTimeout)
		if err != nil {
			return err
		}
		if !passed {
			return fmt.Errorf("the tests of %s do not pass twice: what they said of the replacements proves nothing", name)
		}
	}
	return nil
}

// notJudged are the lines that name what vendoring leaves out.
func (r *bodiesRun) notJudged() []string {
	var lines []string
	for _, folder := range slices.Sorted(maps.Keys(r.vendored)) {
		lines = append(lines, fmt.Sprintf("VENDORED %s: %d files not judged", rules.Escape(folder), r.vendored[folder]))
	}
	return lines
}

// vendorFolder is the vendor folder that holds the file, when HEAD has beside it the go.mod it vendors for, and in it
// the modules.txt go writes.
func (r *bodiesRun) vendorFolder(file string) (string, bool) {
	parts := strings.Split(file, "/")
	for i, part := range parts[:len(parts)-1] {
		module := path.Join(parts[:i]...)
		folder := path.Join(module, part)
		if part == "vendor" && r.atHead(path.Join(module, "go.mod")) && r.atHead(path.Join(folder, "modules.txt")) {
			return folder, true
		}
	}
	return "", false
}

// atHead tells whether the commit judged holds the file, whatever the disk holds.
func (r *bodiesRun) atHead(file string) bool {
	code, _ := r.g.git.Run(r.top, "cat-file", "-e", "HEAD:"+file)
	return code == 0
}

// goProduction tells the files whose functions are judged.
func goProduction(file string) bool { return path.Ext(file) == ".go" && !coverage.IsTestPath(file) }

// changed are the functions HEAD changes since base, and keeps the sources that hold them.
func (r *bodiesRun) changed(repo, base string) ([]gofunc.Func, error) {
	reader := apprules.New(r.g.git)
	files, err := reader.Added(repo, base, "HEAD", goProduction)
	if err != nil {
		return nil, fmt.Errorf("cannot read what %s...HEAD changes: %w", base, err)
	}
	deleted, err := reader.Deleted(repo, base, "HEAD", goProduction)
	if err != nil {
		return nil, fmt.Errorf("cannot read what %s...HEAD deletes: %w", base, err)
	}
	var before, after []gofunc.Func
	// A function may have left a file that is gone.
	for _, f := range append(deleted, files...) {
		if _, vendored := r.vendorFolder(f.Path); vendored {
			continue
		}
		// A base that is not Go holds no function: everything is judged.
		old, _ := gofunc.Parse(f.Path, f.Before)
		before = append(before, old...)
	}
	for _, f := range files {
		if folder, vendored := r.vendorFolder(f.Path); vendored {
			r.vendored[folder]++
			continue
		}
		if f.After == "" {
			continue
		}
		if f.Link {
			return nil, fmt.Errorf("%s is a symbolic link: the gate cannot judge the code it leads to", rules.Escape(f.Path))
		}
		funcs, err := gofunc.Parse(f.Path, f.After)
		if err != nil {
			return nil, errors.New(rules.Escape(err.Error()))
		}
		after = append(after, funcs...)
		r.sources[f.Path] = f.After
	}
	return gofunc.Changed(before, after), nil
}

// verdict is what the gate says of one function: judged and seen by its tests when both are false.
type verdict struct {
	survived bool
	// why the function cannot be judged.
	why string
}

// judgeEach judges the functions, then the exceptions: one excuses a function that cannot be judged, with a reason.
func (r *bodiesRun) judgeEach(changed []gofunc.Func, exceptions map[string]string) ([]string, bool, error) {
	var lines []string
	ok := true
	// judged says, by exception key, whether an exception covers something.
	judged := map[string]bool{}
	for _, f := range changed {
		v, err := r.judge(f)
		if err != nil {
			return nil, false, err
		}
		key := f.File + " " + f.Name
		judged[key] = judged[key] || v.why != ""
		where := fmt.Sprintf("%s:%d %s", rules.Escape(f.File), f.Line, f.Name)
		reason := strings.TrimSpace(exceptions[key])
		switch {
		case v.survived:
			lines, ok = append(lines, "BODY SURVIVED "+where), false
		case v.why != "" && reason != "":
			lines = append(lines, "EXCEPTION "+rules.Escape(key)+" "+rules.Escape(reason))
		case v.why != "":
			lines, ok = append(lines, "BODY NOT JUDGED "+where+": "+v.why), false
		}
	}
	for _, key := range slices.Sorted(maps.Keys(exceptions)) {
		if r.stale(key, judged) {
			lines, ok = append(lines, "STALE EXCEPTION "+rules.Escape(key)), false
		}
	}
	return lines, ok, nil
}

// stale tells whether an exception covers nothing: its function was judged without needing it, or is not there. A
// function the range leaves alone is not judged: nothing says its exception is useless.
func (r *bodiesRun) stale(key string, judged map[string]bool) bool {
	if covers, was := judged[key]; was {
		return !covers
	}
	file, name, _ := strings.Cut(key, " ")
	source, err := r.g.files.Read(path.Join(r.top, file))
	if err != nil {
		return true
	}
	funcs, _ := gofunc.Parse(file, source)
	return !slices.ContainsFunc(funcs, func(f gofunc.Func) bool { return f.Name == name })
}

// module is the folder of the nearest go.mod above the file, and the file from there; false when there is none.
func (r *bodiesRun) module(file string) (dir, rel string, ok bool) {
	for d := path.Dir(file); ; d = path.Dir(d) {
		if r.g.files.IsFile(path.Join(r.top, d, "go.mod")) {
			rel = file
			if d != "." {
				rel = strings.TrimPrefix(file, d+"/")
			}
			return path.Join(r.top, d), rel, true
		}
		if d == "." {
			return "", "", false
		}
	}
}

// judge cuts the function short in every way, until the tests of its package see one.
func (r *bodiesRun) judge(f gofunc.Func) (verdict, error) {
	// A body without statement does nothing a test could see.
	if f.Empty {
		return verdict{}, nil
	}
	dir, rel, ok := r.module(f.File)
	if !ok {
		return verdict{why: "no go.mod above the file"}, nil
	}
	compiles, err := r.tool.Compiles(dir, rel)
	if err != nil || !compiles {
		return verdict{why: "no build here compiles the file"}, err
	}
	replacements, err := gofunc.Replacements(r.sources[f.File], f)
	if err != nil {
		return verdict{}, err
	}
	pkg := "."
	if d := path.Dir(rel); d != "." {
		pkg = "./" + d
	}
	timeout, err := r.baseline(dir, pkg)
	if err != nil {
		return verdict{}, err
	}
	return r.try(f, dir, pkg, timeout, replacements)
}

// baseline runs the tests of the package as they are, once: red, the gate can tell nothing from them.
func (r *bodiesRun) baseline(dir, pkg string) (time.Duration, error) {
	key := dir + " " + pkg
	if timeout, done := r.timeouts[key]; done {
		return timeout, nil
	}
	name := r.name(packageOf{dir, pkg})
	if !r.tool.Build(dir, pkg, "") {
		return 0, fmt.Errorf("%s does not build without any replacement", name)
	}
	start := time.Now()
	passed, err := r.tool.Test(dir, pkg, "", baselineTimeout)
	if err != nil {
		return 0, err
	}
	if !passed {
		return 0, fmt.Errorf("the tests of %s fail without any replacement", name)
	}
	r.timeouts[key] = timeoutFor(time.Since(start))
	return r.timeouts[key], nil
}

// name is the folder of a package from the top of the repository.
func (r *bodiesRun) name(p packageOf) string {
	return rules.Escape(strings.TrimPrefix(path.Join(strings.TrimPrefix(p.dir, r.top), p.pkg), "/"))
}

// try plays the replacements. Of each label, the first that compiles is judged; one the tests see is enough.
func (r *bodiesRun) try(f gofunc.Func, dir, pkg string, timeout time.Duration, replacements []gofunc.Replacement) (verdict, error) {
	compiled := map[string]bool{}
	for _, one := range replacements {
		if compiled[one.Label] {
			continue
		}
		built, passed, err := r.replaced(f.File, dir, pkg, timeout, one.Source)
		if err != nil {
			return verdict{}, err
		}
		compiled[one.Label] = built
		if built && !passed {
			p := packageOf{dir, pkg}
			r.detected[r.name(p)] = p
			return verdict{}, nil
		}
	}
	return unseen(f, compiled), nil
}

// unseen is the verdict of a function whose tests saw no replacement: compiled says which labels had one to judge.
func unseen(f gofunc.Func, compiled map[string]bool) verdict {
	switch {
	case !compiled[gofunc.Zero] && !compiled[gofunc.Set] && !compiled[gofunc.Empty]:
		return verdict{why: "no replacement compiles"}
	case compiled[gofunc.Zero] && !compiled[gofunc.Set] && f.OnlyReturns:
		return verdict{why: "only the zero value compiles and the body is a return"}
	}
	return verdict{survived: true}
}

// replaced builds then tests the package with the file replaced by source.
func (r *bodiesRun) replaced(file, dir, pkg string, timeout time.Duration, source string) (built, passed bool, err error) {
	overlay, remove, err := r.tool.Overlay(path.Join(r.top, file), source)
	if err != nil {
		return false, false, err
	}
	defer remove()
	if !r.tool.Build(dir, pkg, overlay) {
		return false, false, nil
	}
	passed, err = r.tool.Test(dir, pkg, overlay, timeout)
	return true, passed, err
}
