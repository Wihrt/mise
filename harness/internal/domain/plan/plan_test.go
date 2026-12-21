package plan

import (
	"strings"
	"testing"
)

const tasks12 = "### Task 1: `harness lock`\n\n**Slug** `verrou`, préfixe `MFL`. **Criteria:** MFL-001.\n\n- [ ] step\n\n" +
	"### Task 2: les tâches de mutation tournent sous le verrou\n\n**Slug** `mutation-verrou`, préfixe `MFL`. **Criteria:** MFL-005.\n\n"

const task3 = "### Task 3: boucle courte de l'implementer\n\n**Criteria:** MFL-006.\n"

func TestParseReadsSlugs(t *testing.T) {
	p, err := Parse(tasks12)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Tasks) != 2 || p.Tasks[0].Slug != "verrou" || p.Tasks[1].Slug != "mutation-verrou" {
		t.Errorf("tasks = %+v", p.Tasks)
	}
	if p.Tasks[0].Title != "`harness lock`" {
		t.Errorf("title = %q", p.Tasks[0].Title)
	}
}

func TestParseRejectsTaskWithoutSlug(t *testing.T) {
	_, err := Parse(tasks12 + task3)
	if err == nil || !strings.Contains(err.Error(), "Task 3") {
		t.Errorf("err = %v, want one naming Task 3", err)
	}
	_, err = Parse("### Task 1: a\n\n" + tasks12)
	if err == nil || !strings.Contains(err.Error(), "Task 1") {
		t.Errorf("err = %v, want one naming Task 1", err)
	}
	if !strings.Contains(err.Error(), "(a)") {
		t.Errorf("err = %v, want one naming the title", err)
	}
}

func TestParseRejectsEmptyPlan(t *testing.T) {
	if _, err := Parse("# Plan\n\ntext\n"); err == nil {
		t.Error("want an error")
	}
}

func mustParse(t *testing.T) Plan {
	t.Helper()
	p, err := Parse(tasks12)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestNextSkipsDelivered(t *testing.T) {
	task, ok := mustParse(t).Next([]string{"test(verrou): acceptance", "feat(verrou): x"})
	if !ok || task.Slug != "mutation-verrou" {
		t.Errorf("Next = %+v, %v", task, ok)
	}
}

func TestNextIgnoresAcceptanceOnly(t *testing.T) {
	task, ok := mustParse(t).Next([]string{"test(verrou): acceptance", "test(verrou): acceptance, CAT-009 reciblé vers qg"})
	if !ok || task.Slug != "verrou" {
		t.Errorf("Next = %+v, %v", task, ok)
	}
}

func TestNextTestSubjectThatIsNotAcceptanceDelivers(t *testing.T) {
	task, ok := mustParse(t).Next([]string{"test(verrou): accepted case"})
	if !ok || task.Slug == "verrou" {
		t.Errorf("Next = %+v, %v", task, ok)
	}
}

func TestNextDone(t *testing.T) {
	_, ok := mustParse(t).Next([]string{"feat(verrou): x", "fix(mutation-verrou): y"})
	if ok {
		t.Error("want no task left")
	}
}

func TestNextIgnoresOtherSubjects(t *testing.T) {
	subjects := []string{"chore: verrou", "feat(mutation-verrou)"}
	task, ok := mustParse(t).Next(subjects)
	if !ok || task.Slug != "verrou" {
		t.Errorf("Next = %+v, %v", task, ok)
	}
}
