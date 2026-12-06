package testenv

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
)

const initChildEnv = "AVIARY_TESTENV_INIT_CHILD"

func setArgv0(t *testing.T, name string) {
	t.Helper()
	orig := os.Args[0]
	t.Cleanup(func() { os.Args[0] = orig })
	os.Args[0] = name
}

// resetConfigHome clears the config root and points os.TempDir at tmp, so the
// next GoTestConfigHome call creates a directory there.
func resetConfigHome(t *testing.T, tmp string) {
	t.Helper()
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, tmp)
	}
	t.Setenv(configHomeEnv, "")
	configHomeOnce = sync.Once{}
	t.Cleanup(func() { configHomeOnce = sync.Once{} })
}

func TestIsGoTestProcess(t *testing.T) {
	assert.True(t, IsGoTestProcess(), "the running test binary")

	for name, want := range map[string]bool{
		"testenv.test":     true,
		"testenv.test.exe": true,
		"TESTENV.TEST.EXE": true,
		"aviary":           false,
		"aviary.exe":       false,
		"testenv.test.bak": false,
	} {
		t.Run(name, func(t *testing.T) {
			setArgv0(t, filepath.Join("some.test", name))
			assert.Equal(t, want, IsGoTestProcess())
		})
	}
}

func TestGoTestConfigHomeOutsideGoTest(t *testing.T) {
	t.Setenv(configHomeEnv, t.TempDir())
	setArgv0(t, "aviary")
	assert.Empty(t, GoTestConfigHome())
}

func TestGoTestConfigHomeUsesTrimmedOverride(t *testing.T) {
	tmp := t.TempDir()
	resetConfigHome(t, tmp)
	root := filepath.Join(tmp, "override")
	t.Setenv(configHomeEnv, "  "+root+"\t")

	assert.Equal(t, root, GoTestConfigHome())
	entries, err := os.ReadDir(tmp)
	assert.NoError(t, err)
	assert.Empty(t, entries, "an override must not create a directory")
}

func TestGoTestConfigHomeCreatesOneDirectory(t *testing.T) {
	tmp := t.TempDir()
	resetConfigHome(t, tmp)

	root := GoTestConfigHome()
	assert.DirExists(t, root)
	assert.Equal(t, filepath.Clean(tmp), filepath.Dir(root))
	assert.Equal(t, root, os.Getenv(configHomeEnv), "child processes inherit the root")
	assert.Equal(t, root, GoTestConfigHome())

	entries, err := os.ReadDir(tmp)
	assert.NoError(t, err)
	assert.Len(t, entries, 1)
}

func TestGoTestConfigHomeEmptyWhenTempDirFails(t *testing.T) {
	resetConfigHome(t, filepath.Join(t.TempDir(), "missing"))
	assert.Empty(t, GoTestConfigHome())
}

// init runs before any test can set the environment, so check it in a child
// copy of this test binary that inherits both variables.
func TestInitDropsInheritedEnv(t *testing.T) {
	if os.Getenv(initChildEnv) == "1" {
		for _, key := range []string{configBaseEnv, checkoutEnv} {
			_, ok := os.LookupEnv(key)
			assert.False(t, ok, "%s is still set", key)
		}
		return
	}

	exe, err := os.Executable()
	assert.NoError(t, err)
	dir := t.TempDir()
	cmd := exec.Command(exe, "-test.run=^TestInitDropsInheritedEnv$", "-test.v")
	cmd.Env = append(os.Environ(), initChildEnv+"=1", configBaseEnv+"="+dir, checkoutEnv+"="+dir)
	out, err := cmd.CombinedOutput()
	assert.NoError(t, err, "%s", out)
	assert.Contains(t, string(out), "--- PASS: TestInitDropsInheritedEnv")
}
