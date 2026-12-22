package factory

import (
	"errors"
	"slices"
	"strings"
	"testing"

	appplan "github.com/Wihrt/mise/harness/internal/app/plan"
	"github.com/Wihrt/mise/harness/internal/domain/factory"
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
	state   map[string]string
	commits []factory.Commit
}

func (f *fakeRepo) Config(_, key string) (string, bool) { v, ok := f.cfg[key]; return v, ok }
func (f *fakeRepo) AddedFiles(_, _, prefix string) ([]string, error) {
	if prefix != "docs/superpowers/plans" {
		return nil, errors.New("wrong prefix " + prefix)
	}
	return f.added, f.addErr
}
func (f *fakeRepo) HeadTree(string) (string, error)    { return f.tree, f.gitErr }
func (f *fakeRepo) Status(string) (string, error)      { return f.status, f.gitErr }
func (f *fakeRepo) LastSubject(string) (string, error) { return f.subject, f.gitErr }
func (f *fakeRepo) ReadState(_, name string) (string, error) {
	if name != "factory-current" {
		return "", errors.New("wrong state " + name)
	}
	return f.current, f.gitErr
}
func (f *fakeRepo) WriteState(_, name, content string) error {
	if f.written == nil {
		f.written = map[string]string{}
	}
	f.written[name] = content
	f.state[name] = content
	return f.gitErr
}
func (f *fakeRepo) ReadStateOrEmpty(_, name string) (string, error) { return f.state[name], f.gitErr }
func (f *fakeRepo) Commits(_, base string) ([]factory.Commit, error) {
	if base != "b" {
		return nil, errors.New("unknown base " + base)
	}
	return f.commits, f.gitErr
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
	return &fakeRepo{cfg: map[string]string{"factory.base": "b", "factory.spec": "specs/2026-12-21-x-design.md", "factory.tree": "t"}, added: []string{"plans/p.md"}, tree: "t", state: map[string]string{}}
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
	if err != nil || !ok || slug != "two" || repo.written["factory-current"] != "two\n" || repo.written["factory-feedback"] != "" {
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

func TestNextClearsTheFeedback(t *testing.T) {
	repo := newRepo()
	repo.state["factory-feedback"] = "ecart"
	if _, _, err := service(repo, doc, "feat(one): x").Next("/r"); err != nil {
		t.Fatal(err)
	}
	if got, _ := service(repo, doc).Feedback("/r"); got != "" {
		t.Errorf("feedback after next = %q", got)
	}
	repo = newRepo()
	repo.state["factory-feedback"] = "ecart"
	if _, _, err := service(repo, doc, "feat(one): x", "feat(two): y").Next("/r"); err != nil {
		t.Fatal(err)
	}
	if got, _ := service(repo, doc).Feedback("/r"); got != "ecart" {
		t.Errorf("feedback kept when no task is named = %q", got)
	}
}

func TestTaskBase(t *testing.T) {
	repo := newRepo()
	repo.current = "beta"
	repo.commits = []factory.Commit{{Sha: "c1", Parent: "c0", Subject: "feat(alpha): x"}, {Sha: "c2", Parent: "c1", Subject: "test(beta): acceptance"}}
	if got, err := service(repo, doc).TaskBase("/r"); err != nil || got != "c1" {
		t.Errorf("TaskBase = %q, %v", got, err)
	}
	repo.current = "gamma"
	if _, err := service(repo, doc).TaskBase("/r"); err == nil || !strings.Contains(err.Error(), "gamma") {
		t.Errorf("no acceptance commit: %v", err)
	}
	repo = newRepo()
	delete(repo.cfg, "factory.base")
	repo.current = "beta"
	if _, err := service(repo, doc).TaskBase("/r"); err == nil || !strings.Contains(err.Error(), "factory.base") {
		t.Errorf("no base: %v", err)
	}
	repo = newRepo()
	repo.cfg["factory.base"] = "zz"
	repo.current = "beta"
	if _, err := service(repo, doc).TaskBase("/r"); err == nil {
		t.Error("log error not returned")
	}
	repo = newRepo()
	repo.gitErr = errors.New("disk")
	if _, err := service(repo, doc).TaskBase("/r"); err == nil {
		t.Error("state error not returned")
	}
}

func TestReviewVerdict(t *testing.T) {
	repo := newRepo()
	repo.current = "alpha"
	svc := service(repo, doc)
	approved, n, err := svc.ReviewVerdict("/r", "ecart\nREVUE KO\n")
	if err != nil || approved || n != 1 || repo.state["factory-feedback"] != "ecart\nREVUE KO\n" || repo.state["factory-rejections"] != "alpha 1\n" {
		t.Errorf("first refusal = %v, %d, %v, state %v", approved, n, err, repo.state)
	}
	if _, n, _ = svc.ReviewVerdict("/r", "rien\n"); n != 2 || repo.state["factory-rejections"] != "alpha 2\n" {
		t.Errorf("second refusal = %d, state %v", n, repo.state)
	}
	approved, _, err = svc.ReviewVerdict("/r", "bien\nREVUE OK\n")
	if err != nil || !approved || repo.state["factory-feedback"] != "" || repo.state["factory-rejections"] != "alpha 2\n" {
		t.Errorf("approval = %v, %v, state %v", approved, err, repo.state)
	}
	repo.current = "beta"
	if _, n, _ = svc.ReviewVerdict("/r", "ko\n"); n != 1 {
		t.Errorf("refusal of another task = %d, want 1", n)
	}
}

func TestReviewVerdictErrors(t *testing.T) {
	repo := newRepo()
	repo.current = "alpha"
	for _, answer := range []string{"", " \n\t\n"} {
		if _, _, err := service(repo, doc).ReviewVerdict("/r", answer); err == nil {
			t.Errorf("answer %q: want an error", answer)
		}
	}
	repo.gitErr = errors.New("disk")
	for _, answer := range []string{"REVUE OK", "KO"} {
		if _, _, err := service(repo, doc).ReviewVerdict("/r", answer); err == nil {
			t.Errorf("answer %q: git error not returned", answer)
		}
	}
}

func TestReviewBudget(t *testing.T) {
	repo := newRepo()
	repo.current = "alpha"
	svc := service(repo, doc)
	for want := 3; want > 0; want-- {
		left, ok, err := svc.ReviewBudget("/r")
		if err != nil || !ok || left != want {
			t.Errorf("budget = %d, %v, %v, want %d left", left, ok, err, want)
		}
		_, _, _ = svc.ReviewVerdict("/r", "ko")
	}
	if _, ok, err := svc.ReviewBudget("/r"); err != nil || ok {
		t.Errorf("after three refusals: %v, %v", ok, err)
	}
	repo.current = "beta"
	if left, ok, _ := svc.ReviewBudget("/r"); !ok || left != 3 {
		t.Errorf("another task = %d, %v", left, ok)
	}
	repo.gitErr = errors.New("disk")
	if _, _, err := svc.ReviewBudget("/r"); err == nil {
		t.Error("git error not returned")
	}
}

func TestFeedback(t *testing.T) {
	repo := newRepo()
	repo.state["factory-feedback"] = "ecart"
	if got, err := service(repo, doc).Feedback("/r"); err != nil || got != "ecart" {
		t.Errorf("Feedback = %q, %v", got, err)
	}
}

func TestInstruct(t *testing.T) {
	repo := newRepo()
	svc := service(repo, doc)
	if ok, err := svc.Instruct("/r", "A", "I: autre"); err != nil || ok || repo.state["factory-feedback"] != "" {
		t.Errorf("other letter = %v, %v, state %v", ok, err, repo.state)
	}
	if ok, err := svc.Instruct("/r", "A", "A:  corrige \n"); err != nil || !ok || repo.state["factory-feedback"] != "corrige" {
		t.Errorf("instruction = %v, %v, state %v", ok, err, repo.state)
	}
	repo.gitErr = errors.New("disk")
	if _, err := svc.Instruct("/r", "A", "A: x"); err == nil {
		t.Error("write error not returned")
	}
}

func TestStackReadsThePlanAndTheTarget(t *testing.T) {
	repo := func() *fakeRepo {
		return &fakeRepo{
			cfg:     map[string]string{"factory.base": "b", "factory.spec": "specs/2026-01-01-x-design.md", "factory.target": "main"},
			added:   []string{"plans/p.md"},
			commits: []factory.Commit{{Sha: "1", Subject: "test(one): acceptance"}, {Sha: "2", Subject: "feat(one): x"}, {Sha: "3", Subject: "test(two): acceptance"}, {Sha: "4", Subject: "feat(two): y"}},
		}
	}
	got, err := service(repo(), doc).Stack("/r")
	want := []factory.Slice{
		{Branch: "factory/x-one", Base: "main", Sha: "2", Title: "feat(one): x"},
		{Branch: "factory/x-two", Base: "factory/x-one", Sha: "4", Title: "feat(two): y"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Stack = %+v, %v; want %+v", got, err, want)
	}
	for _, key := range []string{"factory.base", "factory.spec", "factory.target"} {
		r := repo()
		delete(r.cfg, key)
		if _, err := service(r, doc).Stack("/r"); err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("without %s: %v", key, err)
		}
	}
	for name, change := range map[string]func(*fakeRepo){
		"no plan": func(r *fakeRepo) { r.added = nil },
		"git log": func(r *fakeRepo) { r.gitErr = errors.New("boom") },
	} {
		r := repo()
		change(r)
		if _, err := service(r, doc).Stack("/r"); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if _, err := service(repo(), "rien").Stack("/r"); err == nil {
		t.Error("unreadable plan: want an error")
	}
}
