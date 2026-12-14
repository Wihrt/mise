package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/Wihrt/mise/harness/internal/adapters/pss"
)

// runK8s runs the k8s commands: pss judges manifests against the Pod Security Standards.
func runK8s(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) < 1 {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	sub, rest := args[0], args[1:]
	if sub != "pss" {
		_, _ = fmt.Fprintln(stderr, usage)
		return 2
	}
	flags := flag.NewFlagSet("k8s pss", flag.ContinueOnError)
	flags.SetOutput(stderr)
	level := flags.String("level", "restricted", "Pod Security Standards level")
	if err := flags.Parse(rest); err != nil || flags.NArg() > 1 {
		return 2
	}
	var manifests []byte
	var err error
	if flags.NArg() == 1 {
		manifests, err = os.ReadFile(flags.Arg(0))
	} else {
		manifests, err = io.ReadAll(stdin)
	}
	var denials []pss.Denial
	if err == nil {
		denials, err = pss.Evaluate(manifests, *level)
	}
	if err != nil {
		_, _ = fmt.Fprintf(stdout, "ERROR %v\n", err)
		return 2
	}
	for _, d := range denials {
		_, _ = fmt.Fprintf(stdout, "DENY %s/%s: %s\n", d.Kind, d.Name, d.Detail)
	}
	if len(denials) > 0 {
		return 1
	}
	_, _ = fmt.Fprintln(stdout, "PASS")
	return 0
}
