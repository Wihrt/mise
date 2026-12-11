package shell

import "os/exec"

// Programs finds installed programs on the PATH.
type Programs struct{}

// NewPrograms builds the finder.
func NewPrograms() *Programs { return &Programs{} }

// Has reports whether the named program is found on the PATH.
func (Programs) Has(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}
