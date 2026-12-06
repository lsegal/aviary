package templates

import (
	"bytes"
	"io/fs"
	"os"
	"strings"
	"testing"
)

// readTree returns the contents of every file in fsys by path.
func readTree(t *testing.T, fsys fs.FS) map[string][]byte {
	t.Helper()
	tree := map[string][]byte{}
	err := fs.WalkDir(fsys, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := fs.ReadFile(fsys, path)
		tree[path] = data
		return err
	})
	if err != nil {
		t.Fatalf("walk template tree: %v", err)
	}
	return tree
}

func TestAgentIsRootedAtTemplateDirectory(t *testing.T) {
	got := readTree(t, Agent())
	want := readTree(t, os.DirFS("agent"))
	if len(want) == 0 {
		t.Fatal("source template directory has no files")
	}

	for path, data := range got {
		if strings.HasPrefix(path, "agent/") {
			t.Errorf("path %q keeps the agent/ prefix", path)
		}
		if source, ok := want[path]; !ok {
			t.Errorf("embedded file %q is not in the source template directory", path)
		} else if !bytes.Equal(data, source) {
			t.Errorf("embedded file %q differs from its source", path)
		}
	}
	// Dotfiles keep otherwise empty directories in the template, so none may be
	// dropped by the embed pattern.
	for path := range want {
		if _, ok := got[path]; !ok {
			t.Errorf("source template file %q is not embedded", path)
		}
	}
}
