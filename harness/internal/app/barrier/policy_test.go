package barrier

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain"
)

type fakePolicies struct {
	policy domain.Policy
	err    error
	path   string
}

func (f *fakePolicies) Read(path string) (domain.Policy, error) {
	f.path = path
	return f.policy, f.err
}

type fakeRepo struct {
	root, common string
	inside       bool
	commonOK     bool
}

func (f fakeRepo) Toplevel(string) (string, bool)  { return f.root, f.inside }
func (f fakeRepo) CommonDir(string) (string, bool) { return f.common, f.commonOK }

func capture(got *domain.Settings) Encoder {
	return func(_ io.Writer, s domain.Settings) error {
		*got = s
		return nil
	}
}

func TestRunOpensTheRepositoryRootNotTheLaunchDirectory(t *testing.T) {
	var got domain.Settings
	pol := &fakePolicies{}
	repo := fakeRepo{root: "/h/proj", common: "/h/proj/.git", inside: true, commonOK: true}
	if err := NewPolicy(pol, repo, capture(&got), "/h", "").Run("/h/proj/sub/dir", "/p.toml", io.Discard); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.AllowWrite, []string{"/h/proj", "/h/proj/.git"}) {
		t.Errorf("AllowWrite = %v, want the repository root and its git dir", got.AllowWrite)
	}
	if pol.path != "/p.toml" {
		t.Errorf("policy read from %q", pol.path)
	}
}

func TestRunFailsOutsideARepositoryWithoutWriting(t *testing.T) {
	for _, repo := range []fakeRepo{{}, {root: "/r", inside: true}} {
		var out bytes.Buffer
		err := NewPolicy(&fakePolicies{}, repo, func(w io.Writer, _ domain.Settings) error {
			_, _ = w.Write([]byte("x"))
			return nil
		}, "/h", "").Run("/d", "/p", &out)
		if !errors.Is(err, ErrNotARepository) || out.Len() != 0 {
			t.Errorf("repo %+v: err %v, output %q", repo, err, out.String())
		}
	}
}

func TestRunFailsWhenThePolicyCannotBeRead(t *testing.T) {
	boom := errors.New("boom")
	repo := fakeRepo{root: "/r", common: "/r/.git", inside: true, commonOK: true}
	var got domain.Settings
	if err := NewPolicy(&fakePolicies{err: boom}, repo, capture(&got), "/h", "").Run("/r", "/p", io.Discard); !errors.Is(err, boom) {
		t.Errorf("err = %v, want %v", err, boom)
	}
}

func TestRunReturnsTheEncodingError(t *testing.T) {
	boom := errors.New("boom")
	repo := fakeRepo{root: "/r", common: "/r/.git", inside: true, commonOK: true}
	err := NewPolicy(&fakePolicies{}, repo, func(io.Writer, domain.Settings) error { return boom }, "/h", "").Run("/r", "/p", io.Discard)
	if !errors.Is(err, boom) {
		t.Errorf("err = %v, want %v", err, boom)
	}
}

func TestPolicyHidesTheSessionSocketDirectoryWithDocker(t *testing.T) {
	repo := fakeRepo{root: "/h/proj", common: "/h/proj/.git", inside: true, commonOK: true}
	pol := &fakePolicies{policy: domain.Policy{Docker: true}}
	var got domain.Settings
	if err := NewPolicy(pol, repo, capture(&got), "/h", "/run/user/1000").Run("/h/proj", "/p.toml", io.Discard); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(got.DenyRead, "/run/user/1000") {
		t.Errorf("DenyRead = %v, want /run/user/1000", got.DenyRead)
	}
}
