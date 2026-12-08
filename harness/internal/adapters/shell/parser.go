// Package shell reads a shell line with a real shell parser.
package shell

import (
	"slices"
	"strconv"
	"strings"

	"mvdan.cc/sh/v3/syntax"

	"github.com/Wihrt/mise/harness/internal/domain"
)

// Parser finds the simple commands of a Bash line, including those in pipes,
// lists, subshells and command substitutions.
type Parser struct{}

// NewParser builds the parser.
func NewParser() *Parser { return &Parser{} }

// Parse returns one invocation per simple command. A line the parser cannot
// read is cut on its separators instead, so that a guard still sees it.
func (p *Parser) Parse(command string) []domain.Invocation {
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(command), "")
	if err != nil {
		return cut(command)
	}
	var invs []domain.Invocation
	printer := syntax.NewPrinter()
	var nodes []syntax.Node
	var scopes []string
	count := 0
	fed := map[*syntax.CallExpr]bool{}         // the commands whose input is a pipe, a redirection or a here-document
	written := map[*syntax.CallExpr][]string{} // the files each command's output redirections write
	syntax.Walk(file, func(node syntax.Node) bool {
		if node == nil { // the end of the node entered last
			if isScope(nodes[len(nodes)-1]) {
				scopes = scopes[:len(scopes)-1]
			}
			nodes = nodes[:len(nodes)-1]
			return true
		}
		nodes = append(nodes, node)
		markFed(node, fed)
		markWrites(printer, node, written)
		if isScope(node) {
			count++
			scopes = append(scopes, strconv.Itoa(count))
		}
		call, ok := node.(*syntax.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}
		var env []string
		for _, a := range call.Assigns {
			value := ""
			if a.Value != nil {
				value = text(printer, a.Value)
			}
			env = append(env, a.Name.Value+"="+value)
		}
		words := make([]string, 0, len(call.Args))
		for _, w := range call.Args {
			words = append(words, text(printer, w))
		}
		invs = append(invs, domain.Invocation{Words: words, Env: env, Scope: strings.Join(scopes, "."), Stdin: fed[call], Writes: written[call]})
		return true
	})
	return invs
}

// markFed marks the command of a statement that reads a redirection or a
// here-document, and the one on the right of a pipe.
func markFed(node syntax.Node, fed map[*syntax.CallExpr]bool) {
	switch n := node.(type) {
	case *syntax.Stmt:
		if call, ok := n.Cmd.(*syntax.CallExpr); ok && slices.ContainsFunc(n.Redirs, readsInput) {
			fed[call] = true
		}
	case *syntax.BinaryCmd:
		if n.Op == syntax.Pipe || n.Op == syntax.PipeAll {
			if call, ok := n.Y.Cmd.(*syntax.CallExpr); ok {
				fed[call] = true
			}
		}
	}
}

// markWrites records, for the command of a statement, the target of each redirection that writes a file.
func markWrites(printer *syntax.Printer, node syntax.Node, written map[*syntax.CallExpr][]string) {
	stmt, ok := node.(*syntax.Stmt)
	if !ok {
		return
	}
	call, ok := stmt.Cmd.(*syntax.CallExpr)
	if !ok {
		return
	}
	for _, r := range stmt.Redirs {
		if writesFile(r) {
			written[call] = append(written[call], text(printer, r.Word))
		}
	}
}

// writesFile tells the redirections that write their target (`>`, `>>`, `>|`, `&>`, `&>>`, `<>`).
func writesFile(r *syntax.Redirect) bool {
	switch r.Op {
	case syntax.RdrOut, syntax.AppOut, syntax.RdrClob, syntax.RdrAll, syntax.AppAll, syntax.RdrInOut:
		return true
	}
	return false
}

// readsInput tells the redirections that feed the standard input of a command.
func readsInput(r *syntax.Redirect) bool {
	if r.N != nil && r.N.Value != "0" {
		return false
	}
	switch r.Op {
	case syntax.RdrIn, syntax.Hdoc, syntax.DashHdoc, syntax.WordHdoc:
		return true
	}
	return false
}

// isScope tells the nodes that run their commands in a subshell of their own.
func isScope(node syntax.Node) bool {
	switch node.(type) {
	case *syntax.Subshell, *syntax.CmdSubst, *syntax.ProcSubst:
		return true
	}
	return false
}

// text is a word as the program receives it when it is literal or quoted;
// an expansion keeps its source text.
func text(printer *syntax.Printer, w *syntax.Word) string {
	var b strings.Builder
	for _, part := range w.Parts {
		switch x := part.(type) {
		case *syntax.Lit:
			b.WriteString(x.Value)
		case *syntax.SglQuoted:
			b.WriteString(x.Value)
		case *syntax.DblQuoted:
			for _, q := range x.Parts {
				if lit, ok := q.(*syntax.Lit); ok {
					b.WriteString(lit.Value)
				} else {
					_ = printer.Print(&b, q)
				}
			}
		default:
			_ = printer.Print(&b, part)
		}
	}
	return b.String()
}

// cut splits a line on && || ; | and then on blanks.
func cut(command string) []domain.Invocation {
	var invs []domain.Invocation
	for _, seg := range strings.FieldsFunc(command, func(r rune) bool { return r == '&' || r == '|' || r == ';' || r == '\n' }) {
		if words := strings.Fields(seg); len(words) > 0 {
			invs = append(invs, domain.Invocation{Words: words})
		}
	}
	return invs
}
