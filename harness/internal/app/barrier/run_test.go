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
}

func (f *fakeLauncher) TempDir() (string, error)     { return f.tmp, nil }
func (f *fakeLauncher) Exists(string) bool           { return !f.missing }
func (f *fakeLauncher) Children(dir string) []string { return f.kids[dir] }
func (f *fakeLauncher) Exec(settings []byte, command, env []string) error {
	f.executed, f.settings, f.command, f.env = true, string(settings), command, env
	return f.execErr
}

func encodeWrite(w io.Writer, s domain.Settings) error {
	_, err := io.WriteString(w, strings.Join(s.AllowWrite, ","))
	return err
}

var insideRepo = fakeRepo{root: "/h/proj", common: "/h/proj/.git", inside: true, commonOK: true}

func TestRunLaunchesTheCommandWithSettingsOpeningTheTempDir(t *testing.T) {
	l := &fakeLauncher{tmp: "/tmp/b"}
	err := NewRun(&fakePolicies{}, insideRepo, encodeWrite, l, "/h").Run("/h/proj", "/p.toml", []string{"git", "status"}, nil)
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
	env := []string{"A=1", "TMPDIR=/nope", "MISE_IGNORED_CONFIG_PATHS=/x"}
	if err := NewRun(&fakePolicies{}, insideRepo, encodeWrite, l, "/h").Run("/h/proj", "/p.toml", []string{"x"}, env); err != nil {
		t.Fatal(err)
	}
	slices.Sort(l.env)
	want := []string{"A=1", "MISE_IGNORED_CONFIG_PATHS=/h/.config/mise/config.local.toml", "TMPDIR=/tmp/b"}
	if !slices.Equal(l.env, want) {
		t.Errorf("env = %v, want %v", l.env, want)
	}
}

func TestRunReportsAMissingCommandWithoutLaunching(t *testing.T) {
	l := &fakeLauncher{missing: true}
	err := NewRun(&fakePolicies{}, insideRepo, encodeWrite, l, "/h").Run("/h/proj", "/p.toml", []string{"nosuch"}, nil)
	if !errors.Is(err, ErrNotFound) || l.executed {
		t.Errorf("err = %v, executed = %v; want ErrNotFound and no launch", err, l.executed)
	}
}

func TestRunFailsOutsideARepositoryWithoutLaunching(t *testing.T) {
	for _, repo := range []fakeRepo{{}, {root: "/r", inside: true}} {
		l := &fakeLauncher{}
		err := NewRun(&fakePolicies{}, repo, encodeWrite, l, "/h").Run("/x", "/p.toml", []string{"x"}, nil)
		if !errors.Is(err, ErrNotARepository) || l.executed {
			t.Errorf("repo %+v: err = %v, executed = %v", repo, err, l.executed)
		}
	}
}

func TestRunReturnsWhatTheFailingPartsReport(t *testing.T) {
	boom := errors.New("boom")
	for name, run := range map[string]*Run{
		"policy":  NewRun(&fakePolicies{err: boom}, insideRepo, encodeWrite, &fakeLauncher{}, "/h"),
		"encoder": NewRun(&fakePolicies{}, insideRepo, func(io.Writer, domain.Settings) error { return boom }, &fakeLauncher{}, "/h"),
		"exec":    NewRun(&fakePolicies{}, insideRepo, encodeWrite, &fakeLauncher{execErr: boom}, "/h"),
	} {
		if err := run.Run("/h/proj", "/p.toml", []string{"x"}, nil); !errors.Is(err, boom) {
			t.Errorf("%s: err = %v, want boom", name, err)
		}
	}
}

func TestRunSplitsAReadPathHoldingTheRepository(t *testing.T) {
	l := &fakeLauncher{tmp: "/tmp/b", kids: map[string][]string{"/h/cfg": {"proj", "other"}}}
	repo := fakeRepo{root: "/h/cfg/proj", common: "/h/cfg/proj/.git", inside: true, commonOK: true}
	pol := &fakePolicies{policy: domain.Policy{Read: []string{"/h/cfg"}}}
	var got domain.Settings
	if err := NewRun(pol, repo, capture(&got), l, "/h").Run("/h/cfg/proj", "/p.toml", []string{"x"}, nil); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(got.AllowRead, "/h/cfg") || !slices.Contains(got.AllowRead, "/h/cfg/other") {
		t.Errorf("AllowRead = %v, want /h/cfg split into its entries", got.AllowRead)
	}
}
