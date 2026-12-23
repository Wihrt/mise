package gate

import (
	"errors"
	"path"
	"sort"
	"strings"
)

// The fakes below stand for git, the file system and mise: the use cases run
// without any process or file.

type fakeFiles map[string]string

func (f fakeFiles) Read(path string) (string, error) {
	if text, ok := f[path]; ok {
		return text, nil
	}
	return "", errors.New("no such file")
}
func (f fakeFiles) Write(path, content string) error {
	f[path] = content
	return nil
}
func (f fakeFiles) IsFile(path string) bool    { _, ok := f[path]; return ok }
func (f fakeFiles) Remove(path string)         { delete(f, path) }
func (f fakeFiles) Resolve(path string) string { return path }
func (f fakeFiles) List(dir string) ([]string, error) {
	var names []string
	for name := range f {
		if strings.HasPrefix(name, dir+"/") && strings.HasSuffix(name, ".xml") {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names, nil
}
func (f fakeFiles) ReadLimited(path string, _ int64) (string, error) { return f.Read(path) }
func (f fakeFiles) MkdirAll(string) error                            { return nil }

// committing is git for a commit that holds the files of the fake file system, whose paths are those of the folder git
// is run in; then answers the rest.
type committing struct {
	then  Git
	files fakeFiles
}

func (g committing) Run(dir string, args ...string) (int, string) {
	switch line := strings.Join(args, " "); {
	// No ref is called like a revision.
	case args[0] == "show-ref":
		return 1, ""
	case line == "rev-parse --verify HEAD":
		return 0, "HEAD\n"
	case strings.HasPrefix(line, "ls-tree -r "):
		var list strings.Builder
		for name := range g.files {
			if file, ok := strings.CutPrefix(name, strings.TrimPrefix(dir+"/", "./")); ok {
				list.WriteString("100644 blob 0\t" + file + "\x00")
			}
		}
		return 0, list.String()
	case strings.HasPrefix(line, "ls-tree "):
		if _, ok := g.files[path.Join(dir, args[len(args)-1])]; ok {
			return 0, args[len(args)-1] + "\n"
		}
		return 0, ""
	case args[0] == "cat-file":
		_, file, _ := strings.Cut(args[2], ":")
		if text, ok := g.files[path.Join(dir, file)]; ok && strings.HasPrefix(file, "./") {
			return 0, text
		}
	}
	if g.then == nil {
		return 0, ""
	}
	return g.then.Run(dir, args...)
}
