package app

import "testing"

type fakeAppender struct{ path, content string }

func (f *fakeAppender) Append(path, content string) error {
	f.path, f.content = path, content
	return nil
}

func TestAgentEnvAppendsTheVariablesToTheEnvFile(t *testing.T) {
	files := &fakeAppender{}
	NewAgentEnv(files).Run("/home/me", "/tmp/env")
	want := "export MISE_DATA_DIR='/home/me/.local/share/mise-agent'\n" +
		"export MISE_CACHE_DIR='/home/me/.cache/mise-agent'\n" +
		"export MISE_SHARED_INSTALL_DIRS='/home/me/.local/share/mise/installs'\n" +
		"export MISE_IGNORED_CONFIG_PATHS='/home/me/.config/mise/config.local.toml'\n" +
		"export PREK_HOME='/home/me/.cache/agent/prek'\n" +
		"export GOMODCACHE='/home/me/.cache/agent/go-mod'\n" +
		"export GOCACHE='/home/me/.cache/agent/go-build'\n" +
		"export UV_CACHE_DIR='/home/me/.cache/agent/uv'\n"
	if files.path != "/tmp/env" || files.content != want {
		t.Errorf("path %q content %q", files.path, files.content)
	}
}

func TestAgentEnvWritesNothingWithoutAnEnvFile(t *testing.T) {
	files := &fakeAppender{}
	NewAgentEnv(files).Run("/home/me", "")
	if files.path != "" || files.content != "" {
		t.Errorf("wrote %q to %q", files.content, files.path)
	}
}
