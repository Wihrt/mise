package factory

import (
	"errors"
	"strings"
	"testing"

	appplan "github.com/Wihrt/mise/harness/internal/app/plan"
)

type fakeRepo struct {
	cfg     map[string]string
	added   []string
	addErr  error
	tree    string
	status  string
	written map[string]string
	gitErr  error
	subject string
	current string
}

func (f *fakeRepo) Config(_, key string) (string, bool) { v, ok := f.cfg[key]; return v, ok }
func (f *fakeRepo) AddedFiles(_, _, prefix string) ([]string, error) {
	if prefix != "docs/superpowers/plans" {
		return nil, errors.New("wrong prefix " + prefix)
	}
	return f.added, f.addErr
}
func (f *fakeRepo) HeadTree(string) (string, error) { return f.tree, f.gitErr }
func (f *fakeRepo) Status(string) (string, error)   { return f.status, f.gitErr }
func (f *fakeRepo) LastSubject(string) (string, error) { return f.subject, f.gitErr }
func (f *fakeRepo) ReadState(_, name string) (string, error) {
	if name != "factory-current" {
		return "", errors.New("wrong state " + name)
	}
	return f.current, f.gitErr
}
func (f *fakeRepo) WriteState(_, name, content string) error {
	f.written = map[string]string{name: content}
	return f.gitErr
}

type fakeReader struct{ text string }

func (f fakeReader) Read(path string) (string, error) {
	if path != "/r/plans/p.md" {
		return "", errors.New("read " + path)
	}
	return f.text, nil
}

type fakeLog struct{ subjects []string }

func (f fakeLog) Subjects(_, base string) ([]string, error) {
	if base != "b" {
		return nil, errors.New("unknown base " + base)
	}
	return f.subjects, nil
}

const doc = "### Task 1: a\n\n**Slug** `one`\n\n### Task 2: b\n\n**Slug** `two`\n"

func service(repo *fakeRepo, text string, subjects ...string) *Service {
	return New(repo, appplan.New(fakeReader{text: text}, fakeLog{subjects: subjects}))
}

func newRepo() *fakeRepo {
	return &fakeRepo{cfg: map[string]string{"factory.base": "b", "factory.spec": "specs/2026-12-21-x-design.md", "factory.tree": "t"}, added: []string{"plans/p.md"}, tree: "t"}
}

func TestPlanReady(t *testing.T) {
	file, err := service(newRepo(), doc).PlanReady("/r")
	if err != nil || file != "plans/p.md" {
		t.Errorf("PlanReady = %q, %v", file, err)
	}
	if _, err := service(newRepo(), "### Task 1: sans\n").PlanReady("/r"); err == nil || !strings.Contains(err.Error(), "sans") {
		t.Errorf("unreadable plan: %v", err)
	}
}

func TestNextStoresSlug(t *testing.T) {
	repo := newRepo()
	slug, ok, err := service(repo, doc, "feat(one): x").Next("/r")
	if err != nil || !ok || slug != "two" || repo.written["factory-current"] != "two\n" {
		t.Errorf("Next = %q, %v, %v, written %v", slug, ok, err, repo.written)
	}
	repo = newRepo()
	_, ok, err = service(repo, doc, "feat(one): x", "feat(two): y").Next("/r")
	if err != nil || ok || repo.written != nil {
		t.Errorf("Next done = %v, %v, written %v", ok, err, repo.written)
	}
	repo = newRepo()
	repo.gitErr = errors.New("disk")
	if _, _, err = service(repo, doc).Next("/r"); err == nil {
		t.Error("write error not returned")
	}
}

func TestRemaining(t *testing.T) {
	repo := newRepo()
	slug, ok, err := service(repo, doc, "feat(one): x").Remaining("/r")
	if err != nil || !ok || slug != "two" || repo.written != nil {
		t.Errorf("Remaining = %q, %v, %v", slug, ok, err)
	}
	if _, ok, err = service(repo, doc, "feat(one): x", "feat(two): y").Remaining("/r"); err != nil || ok {
		t.Errorf("Remaining done = %v, %v", ok, err)
	}
}

func TestPlanErrors(t *testing.T) {
	for name, tc := range map[string]struct {
		mutate func(*fakeRepo)
		want   string
	}{
		"no base":     {func(r *fakeRepo) { delete(r.cfg, "factory.base") }, "factory.base"},
		"no plan":     {func(r *fakeRepo) { r.added = nil }, "found 0"},
		"two plans":   {func(r *fakeRepo) { r.added = []string{"a", "b"} }, "found 2"},
		"diff fails":  {func(r *fakeRepo) { r.addErr = errors.New("bad base") }, "bad base"},
		"unknown log": {func(r *fakeRepo) { r.cfg["factory.base"] = "zz" }, "unknown base"},
	} {
		repo := newRepo()
		tc.mutate(repo)
		_, err := service(repo, doc).PlanReady("/r")
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", name, err, tc.want)
		}
	}
}

func TestReviewWrote(t *testing.T) {
	repo := newRepo()
	if why, err := service(repo, doc).ReviewWrote("/r"); why != "" || err != nil {
		t.Errorf("clean = %q, %v", why, err)
	}
	repo.status = "M a"
	if why, _ := service(repo, doc).ReviewWrote("/r"); why == "" {
		t.Error("dirty tree not seen")
	}
	repo = newRepo()
	repo.tree = "other"
	if why, _ := service(repo, doc).ReviewWrote("/r"); why == "" {
		t.Error("new tree not seen")
	}
	repo = newRepo()
	delete(repo.cfg, "factory.tree")
	if _, err := service(repo, doc).ReviewWrote("/r"); err == nil || !strings.Contains(err.Error(), "factory.tree") {
		t.Errorf("err = %v", err)
	}
	repo = newRepo()
	repo.gitErr = errors.New("git")
	if _, err := service(repo, doc).ReviewWrote("/r"); err == nil {
		t.Error("git error not returned")
	}
}

func TestBranch(t *testing.T) {
	name, err := service(newRepo(), doc).Branch("/r")
	if err != nil || name != "factory/x" {
		t.Errorf("Branch = %q, %v", name, err)
	}
	repo := newRepo()
	delete(repo.cfg, "factory.spec")
	if _, err := service(repo, doc).Branch("/r"); err == nil || !strings.Contains(err.Error(), "factory.spec") {
		t.Errorf("err = %v", err)
	}
}

func TestNotDelivered(t *testing.T) {
	repo := newRepo()
	repo.current, repo.subject = "one", "feat(one): x"
	if why, err := service(repo, doc).NotDelivered("/r"); err != nil || why != "" {
		t.Errorf("delivered = %q, %v", why, err)
	}
	repo.subject = "test(one): acceptance"
	if why, err := service(repo, doc).NotDelivered("/r"); err != nil || why == "" {
		t.Errorf("acceptance last = %q, %v", why, err)
	}
	repo.gitErr = errors.New("disk")
	if _, err := service(repo, doc).NotDelivered("/r"); err == nil {
		t.Error("git error not returned")
	}
}
