package plan

import (
	"errors"
	"strings"
	"testing"
)

type fakeReader struct {
	text string
	err  error
}

func (f fakeReader) ReadFile(string) ([]byte, error) { return []byte(f.text), f.err }

type fakeLog struct {
	subjects []string
	err      error
}

func (f fakeLog) Subjects(string, string) ([]string, error) { return f.subjects, f.err }

const doc = "### Task 1: a\n\n**Slug** `one`\n\n### Task 2: b\n\n**Slug** `two`\n"

func TestNext(t *testing.T) {
	task, ok, err := New(fakeReader{text: doc}, fakeLog{subjects: []string{"feat(one): x"}}).Next(".", "p.md", "b")
	if err != nil || !ok || task.Slug != "two" {
		t.Errorf("Next = %+v, %v, %v", task, ok, err)
	}
	_, ok, err = New(fakeReader{text: doc}, fakeLog{subjects: []string{"feat(one): x", "feat(two): y"}}).Next(".", "p.md", "b")
	if err != nil || ok {
		t.Errorf("Next = %v, %v; want done", ok, err)
	}
}

func TestNextErrors(t *testing.T) {
	boom := errors.New("boom")
	cases := map[string]*Service{
		"read":  New(fakeReader{err: boom}, fakeLog{}),
		"parse": New(fakeReader{text: "nothing"}, fakeLog{}),
		"log":   New(fakeReader{text: doc}, fakeLog{err: boom}),
	}
	for name, s := range cases {
		if _, _, err := s.Next(".", "p.md", "b"); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	_, _, err := cases["read"].Next(".", "p.md", "b")
	if !strings.Contains(err.Error(), "read plan") || !errors.Is(err, boom) {
		t.Errorf("err = %v", err)
	}
}
