// Package shell reads a shell line with a real shell parser.
package shell

import (
	"regexp"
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
//
// The string of a shell called directly with -c is read too when it is literal, or a variable the
// line itself sets once: the commands of the string follow the shell, in a scope of their own.
func (p *Parser) Parse(command string) []domain.Invocation { return parse(command, 0) }

// variable is what a statement NAME=value alone, in one scope, gave to NAME.
type variable struct {
	value string
	read  bool // the value is literal
	count int  // how many times the scope assigns it
}

func parse(command string, depth int) []domain.Invocation {
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(command), "")
	if err != nil {
		return cut(command)
	}
	var invs []domain.Invocation
	printer := syntax.NewPrinter()
	var nodes []syntax.Node
	var scopes []string
	count := 0
	timed := map[*syntax.CallExpr]bool{}       // the commands the `time` keyword launches
	vars := map[string]*variable{}             // by scope and name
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
		if t, ok := node.(*syntax.TimeClause); ok && t.Stmt != nil {
			if call, ok := t.Stmt.Cmd.(*syntax.CallExpr); ok {
				timed[call] = true
			}
		}
		markFed(node, fed)
		markWrites(printer, node, written)
		if isScope(node) {
			count++
			scopes = append(scopes, strconv.Itoa(count))
		}
		call, ok := node.(*syntax.CallExpr)
		if ok && len(call.Args) == 0 {
			for _, a := range call.Assigns {
				key := strings.Join(scopes, ".") + " " + a.Name.Value
				if vars[key] == nil {
					vars[key] = &variable{}
				}
				vars[key].count++
				vars[key].value, vars[key].read = literal(printer, a.Value, a.Append)
			}
		}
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
		if timed[call] {
			words = append(words, "time") // the keyword launches the command as the program does
		}
		for _, w := range call.Args {
			words = append(words, text(printer, w))
		}
		inv := domain.Invocation{Words: words, Env: env, Scope: strings.Join(scopes, "."), Stdin: fed[call], Writes: written[call]}
		var inner []domain.Invocation
		if n, direct := domain.ShellString(inv); direct && depth < domain.MaxDepth && len(call.Args) == n+1 { // a word after the string is its $0 or its arguments
			if str, read := shellString(printer, call.Args[n], vars, strings.Join(scopes, "."), command); read {
				inv.StringRead = true
				count++
				child := strings.Join(append(slices.Clone(scopes), strconv.Itoa(count)), ".")
				for _, in := range parse(str, depth+1) {
					if in.Scope != "" {
						in.Scope = child + "." + in.Scope
					} else {
						in.Scope = child
					}
					inner = append(inner, in)
				}
			}
		}
		invs = append(invs, inv)
		invs = append(invs, inner...)
		return true
	})
	return invs
}

// shellString is the string a shell runs when its word is literal, or a variable (`$NAME`, `"$NAME"`)
// that its scope set exactly once to a literal and that the line names nowhere else.
func shellString(printer *syntax.Printer, w *syntax.Word, vars map[string]*variable, scope, command string) (string, bool) {
	if str, ok := literal(printer, w, false); ok {
		return str, true
	}
	if len(w.Parts) == 1 {
		part := w.Parts[0]
		if q, ok := part.(*syntax.DblQuoted); ok && len(q.Parts) == 1 {
			part = q.Parts[0]
		}
		if p, ok := part.(*syntax.ParamExp); ok && p.Short {
			if v := vars[scope+" "+p.Param.Value]; v != nil && v.count == 1 && v.read && appearances(command, p.Param.Value) == 2 {
				return v.value, true
			}
		}
	}
	return "", false
}

// appearances counts the whole-word occurrences of a name in the line, wherever they stand.
func appearances(command, name string) int {
	return len(regexp.MustCompile(`(^|[^A-Za-z0-9_])`+regexp.QuoteMeta(name)+`($|[^A-Za-z0-9_])`).FindAllStringIndex(command, -1))
}

// literal is the text of a word made of literals and quotes without any expansion nor backslash.
func literal(printer *syntax.Printer, w *syntax.Word, appended bool) (string, bool) {
	if w == nil || appended {
		return "", false
	}
	for _, part := range w.Parts {
		switch x := part.(type) {
		case *syntax.Lit, *syntax.SglQuoted:
		case *syntax.DblQuoted:
			for _, q := range x.Parts {
				if _, ok := q.(*syntax.Lit); !ok {
					return "", false
				}
			}
		default:
			return "", false
		}
	}
	str := text(printer, w)
	return str, !strings.Contains(str, `\`) // the child shell would read a backslash differently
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
