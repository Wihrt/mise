package srt

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Wihrt/mise/harness/internal/domain"
)

func TestEncodeWritesTheSrtSettings(t *testing.T) {
	var b bytes.Buffer
	err := Encode(&b, domain.Settings{AllowedDomains: []string{"a.example"}, DenyRead: []string{"/h"}, AllowRead: []string{"/h/r"}, AllowWrite: []string{"/h/w"}, DenyWrite: []string{"/h/d"}, AllowAllUnixSockets: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"allowedDomains": [`, `"a.example"`, `"deniedDomains": []`, `"allowAllUnixSockets": true`, `"denyRead": [`, `"/h"`, `"allowRead": [`, `"/h/r"`, `"allowWrite": [`, `"/h/w"`, `"denyWrite": [`, `"/h/d"`} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("settings lack %s:\n%s", want, b.String())
		}
	}
}

func TestEncodeNeverWritesNull(t *testing.T) {
	var b bytes.Buffer
	if err := Encode(&b, domain.Settings{}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), "null") {
		t.Errorf("settings hold null:\n%s", b.String())
	}
}
