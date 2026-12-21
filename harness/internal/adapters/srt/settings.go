// Package srt writes the settings file of the srt sandbox runtime.
package srt

import (
	"encoding/json"
	"io"

	"github.com/Wihrt/mise/harness/internal/domain"
)

type settings struct {
	Network struct {
		AllowedDomains      []string `json:"allowedDomains"`
		DeniedDomains       []string `json:"deniedDomains"`
		AllowAllUnixSockets bool     `json:"allowAllUnixSockets"`
	} `json:"network"`
	Filesystem struct {
		DenyRead   []string `json:"denyRead"`
		AllowRead  []string `json:"allowRead"`
		AllowWrite []string `json:"allowWrite"`
		DenyWrite  []string `json:"denyWrite"`
	} `json:"filesystem"`
}

// Encode writes s as the JSON settings srt reads; lists are never null.
func Encode(w io.Writer, s domain.Settings) error {
	var out settings
	out.Network.AllowedDomains = list(s.AllowedDomains)
	out.Network.DeniedDomains = []string{}
	out.Network.AllowAllUnixSockets = s.AllowAllUnixSockets
	out.Filesystem.DenyRead = list(s.DenyRead)
	out.Filesystem.AllowRead = list(s.AllowRead)
	out.Filesystem.AllowWrite = list(s.AllowWrite)
	out.Filesystem.DenyWrite = list(s.DenyWrite)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

func list(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
