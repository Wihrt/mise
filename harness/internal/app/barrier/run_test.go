package barrier

import (
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain"
)

type fakeLauncher struct {
	missing  bool
	tmp      string
	execErr  error
	executed bool
	settings string
	command  []string
	env      []string
	kids     map[string][]string
	present  map[string]bool
	global   string
	files    map[string]string
	made     []string
}

func (f *fakeLauncher) TempDir() (string, error) { return f.tmp, nil }
func (f *fakeLauncher) MakeDir(d string) error { f.made = append(f.made, d); return nil }
func (f *fakeLauncher) Exists(string) bool       { return !f.missing }
func (f *fakeLauncher) Present(p string) bool    { return f.present[p] }
func (f *fakeLauncher) GlobalExcludes() string   { return f.global }
func (f *fakeLauncher) WriteFile(dir, name, content string) (string, error) {
	if f.files == nil {
		f.files = map[string]string{}
	}
	f.files[dir+"/"+name] = content
	return dir + "/" + name, nil
}
func (f *fakeLauncher) Children(dir string) []string { return f.kids[dir] }
func (f *fakeLauncher) Exec(settings []byte, command, env []string) error {
	f.executed, f.settings, f.command, f.env = true, string(settings), command, env
	return f.execErr
}

func encodeWrite(w io.Writer, s domain.Settings) error {
	_, err := io.WriteString(w, strings.Join(s.AllowWrite, ","))
	return err
}

var insideRepo = fakeRunRepo{fakeRepo: fakeRepo{root: "/h/proj", common: "/h/proj/.git", inside: true, commonOK: true}, prefix: "sub/", prefixOK: true}

type fakeRunRepo struct {
	fakeRepo
	prefix   string
	prefixOK bool
}

func (f fakeRunRepo) Prefix(string) (string, bool) { return f.prefix, f.prefixOK }

func TestRunLaunchesTheCommandWithSettingsOpeningTheTempDir(t *testing.T) {
	l := &fakeLauncher{tmp: "/tmp/b"}
	err := NewRun(&fakePolicies{}, insideRepo, encodeWrite, l, "/h", "/run/user/1000").Run("/h/proj", "/p.toml", []string{"git", "status"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if l.settings != "/h/proj,/h/proj/.git,/tmp/b" {
		t.Errorf("settings = %q, want the repository, its git dir and the temp dir opened for writing", l.settings)
	}
	if !slices.Equal(l.command, []string{"git", "status"}) {
		t.Errorf("command = %v", l.command)
	}
}

func TestRunSetsTmpdirAndMiseIgnoredConfigReplacingTheInherited(t *testing.T) {
	l := &fakeLauncher{tmp: "/tmp/b"}
	env := []string{"A=1", "TMPDIR=/nope", "CLAUDE_CODE_TMPDIR=/nope", "MISE_IGNORED_CONFIG_PATHS=/x"}
	if err := NewRun(&fakePolicies{}, insideRepo, encodeWrite, l, "/h", "/run/user/1000").Run("/h/proj", "/p.toml", []string{"x"}, env); err != nil {
		t.Fatal(err)
	}
	slices.Sort(l.env)
	want := []string{"A=1", "CLAUDE_CODE_TMPDIR=/tmp/b", "MISE_IGNORED_CONFIG_PATHS=/h/.config/mise/config.local.toml", "TMPDIR=/tmp/b"}
	l.env = slices.DeleteFunc(l.env, func(e string) bool { return strings.HasPrefix(e, "GIT_CONFIG_") })
	if !slices.Equal(l.env, want) {
		t.Errorf("env = %v, want %v", l.env, want)
	}
}

func TestRunReportsAMissingCommandWithoutLaunching(t *testing.T) {
	l := &fakeLauncher{missing: true}
	err := NewRun(&fakePolicies{}, insideRepo, encodeWrite, l, "/h", "/run/user/1000").Run("/h/proj", "/p.toml", []string{"nosuch"}, nil)
	if !errors.Is(err, ErrNotFound) || l.executed {
		t.Errorf("err = %v, executed = %v; want ErrNotFound and no launch", err, l.executed)
	}
}

func TestRunFailsOutsideARepositoryWithoutLaunching(t *testing.T) {
	for _, repo := range []fakeRunRepo{{}, {fakeRepo: fakeRepo{root: "/r", inside: true}}, {fakeRepo: insideRepo.fakeRepo}} {
		l := &fakeLauncher{}
		err := NewRun(&fakePolicies{}, repo, encodeWrite, l, "/h", "/run/user/1000").Run("/x", "/p.toml", []string{"x"}, nil)
		if !errors.Is(err, ErrNotARepository) || l.executed {
			t.Errorf("repo %+v: err = %v, executed = %v", repo, err, l.executed)
		}
	}
}

func TestRunReturnsWhatTheFailingPartsReport(t *testing.T) {
	boom := errors.New("boom")
	for name, run := range map[string]*Run{
		"policy":  NewRun(&fakePolicies{err: boom}, insideRepo, encodeWrite, &fakeLauncher{}, "/h", "/run/user/1000"),
		"encoder": NewRun(&fakePolicies{}, insideRepo, func(io.Writer, domain.Settings) error { return boom }, &fakeLauncher{}, "/h", "/run/user/1000"),
		"exec":    NewRun(&fakePolicies{}, insideRepo, encodeWrite, &fakeLauncher{execErr: boom}, "/h", "/run/user/1000"),
	} {
		if err := run.Run("/h/proj", "/p.toml", []string{"x"}, nil); !errors.Is(err, boom) {
			t.Errorf("%s: err = %v, want boom", name, err)
		}
	}
}

func TestRunSplitsAReadPathHoldingTheRepository(t *testing.T) {
	l := &fakeLauncher{tmp: "/tmp/b", kids: map[string][]string{"/h/cfg": {"proj", "other"}}}
	repo := fakeRunRepo{fakeRepo: fakeRepo{root: "/h/cfg/proj", common: "/h/cfg/proj/.git", inside: true, commonOK: true}, prefixOK: true}
	pol := &fakePolicies{policy: domain.Policy{Read: []string{"/h/cfg"}}}
	var got domain.Settings
	if err := NewRun(pol, repo, capture(&got), l, "/h", "/run/user/1000").Run("/h/cfg/proj", "/p.toml", []string{"x"}, nil); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(got.AllowRead, "/h/cfg") || !slices.Contains(got.AllowRead, "/h/cfg/other") {
		t.Errorf("AllowRead = %v, want /h/cfg split into its entries", got.AllowRead)
	}
}

func TestRunHidesTheMissingMasksFromGitKeepingTheGlobalExcludes(t *testing.T) {
	l := &fakeLauncher{tmp: "/tmp/b", global: "*.swp", present: map[string]bool{"/h/proj/sub/.gitmodules": true}}
	if err := NewRun(&fakePolicies{}, insideRepo, encodeWrite, l, "/h", "/run/user/1000").Run("/h/proj/sub", "/p.toml", []string{"x"}, nil); err != nil {
		t.Fatal(err)
	}
	got := l.files["/tmp/b/git-excludes"]
	if !strings.HasPrefix(got, "*.swp\n") || !strings.Contains(got, "\n/sub/.bashrc\n") || strings.Contains(got, ".gitmodules") {
		t.Errorf("excludes = %q, want the global ones then the absent masks anchored at the root, not the present .gitmodules", got)
	}
	env := strings.Join(l.env, " ")
	for _, want := range []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=core.excludesFile", "GIT_CONFIG_VALUE_0=/tmp/b/git-excludes"} {
		if !strings.Contains(env, want) {
			t.Errorf("env %v lacks %s", l.env, want)
		}
	}
}

func TestRunHidesTheSessionSocketDirectoryOfTheLauncher(t *testing.T) {
	pol := &fakePolicies{policy: domain.Policy{Docker: true}}
	var got domain.Settings
	if err := NewRun(pol, insideRepo, capture(&got), &fakeLauncher{tmp: "/tmp/b"}, "/h", "/run/user/1234").Run("/h/proj", "/p.toml", []string{"x"}, nil); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(got.DenyRead, "/run/user/1234") {
		t.Errorf("DenyRead = %v, want /run/user/1234", got.DenyRead)
	}
}

func TestRunAddsThePolicyVariablesWithTheLauncherWinning(t *testing.T) {
	l := &fakeLauncher{tmp: "/tmp/b"}
	pol := &fakePolicies{policy: domain.Policy{Env: map[string]string{"GOCACHE": "~/go-build", "TMPDIR": "/nope"}}}
	if err := NewRun(pol, insideRepo, encodeWrite, l, "/h", "/run/user/1000").Run("/h/proj", "/p.toml", []string{"x"}, []string{"GOCACHE=/host"}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"GOCACHE=/h/go-build", "TMPDIR=/tmp/b"} {
		if !slices.Contains(l.env, want) {
			t.Errorf("env %v lacks %s", l.env, want)
		}
	}
	if slices.Contains(l.env, "GOCACHE=/host") || slices.Contains(l.env, "TMPDIR=/nope") {
		t.Errorf("env %v keeps a overridden value", l.env)
	}
}

func TestRunCreatesTheWritePathsOfThePolicyBeforeLaunching(t *testing.T) {
	l := &fakeLauncher{tmp: "/tmp/b"}
	pol := &fakePolicies{policy: domain.Policy{Write: []string{"~/.cache/opencode", "/srv/w"}}}
	if err := NewRun(pol, insideRepo, encodeWrite, l, "/h", "/run/user/1000").Run("/h/proj", "/p.toml", []string{"x"}, nil); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(l.made, []string{"/h/.cache/opencode", "/srv/w"}) {
		t.Errorf("created %v", l.made)
	}
}
