package evidence

import (
	"slices"
	"testing"
)

func TestParseWaiver(t *testing.T) {
	message := "fix: x\n\nSans-critere:  typo in a message \r\nSans-critere:\nSans-critere:   \nSee Sans-critere: quoted\nSans-critere: second"
	if got, want := ParseWaiver(message), []string{"typo in a message", "second"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
