package pathguard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A per-process configuration folder, with the policy file in it and a neighbour that is not protected.
func configFolder(t *testing.T) (dir, policy string) {
	t.Helper()
	dir = filepath.Join(t.TempDir(), "cfg")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DATUM_CONFIG_DIR", dir)
	policy = filepath.Join(dir, "features.json")
	if err := os.WriteFile(policy, []byte(`{"schema":1,"features":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, policy
}

func TestWriteProtected(t *testing.T) {
	dir, policy := configFolder(t)
	protected := []string{
		policy, // the file itself
		filepath.Join(dir, "..", "cfg", "features.json"), // the same file by a roundabout path
		filepath.Join(policy, "child"),                   // inside it (would turn the file into a folder)
		dir,                                              // the folder that holds it
		filepath.Dir(dir),                                // a folder above it
	}
	for _, p := range protected {
		if !WriteProtected(p) {
			t.Errorf("%s should be protected", p)
		}
		if err := CheckWrite(p); err == nil || !strings.Contains(err.Error(), "only the user changes") {
			t.Errorf("CheckWrite(%s) = %v", p, err)
		}
	}
	free := []string{
		filepath.Join(dir, "models.json"),
		filepath.Join(dir, "features.json.bak"),
		filepath.Join(dir, "features.jsonx"),
		filepath.Join(dir, "sub", "features.json"),
		filepath.Join(filepath.Dir(dir), "cfg-other", "x"),
	}
	for _, p := range free {
		if WriteProtected(p) {
			t.Errorf("%s should not be protected", p)
		}
		if err := CheckWrite(p); err != nil {
			t.Errorf("CheckWrite(%s) = %v", p, err)
		}
	}
}

// The policy file does not have to exist: a write that would create it is refused too.
func TestWriteProtectedBeforeTheFileExists(t *testing.T) {
	dir, policy := configFolder(t)
	if err := os.Remove(policy); err != nil {
		t.Fatal(err)
	}
	if !WriteProtected(policy) {
		t.Error("a file that does not exist yet must still be protected")
	}
	if WriteProtected(filepath.Join(dir, "other.json")) {
		t.Error("a neighbour must not be protected")
	}
}

// A link elsewhere that points at the policy file, or at its folder, is seen for what it is.
func TestWriteProtectedThroughALink(t *testing.T) {
	dir, policy := configFolder(t)
	work := t.TempDir()
	fileLink := filepath.Join(work, "innocent.json")
	dirLink := filepath.Join(work, "folder")
	if err := os.Symlink(policy, fileLink); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dir, dirLink); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{fileLink, filepath.Join(dirLink, "features.json"), dirLink} {
		if !WriteProtected(p) {
			t.Errorf("%s reaches the policy through a link and must be protected", p)
		}
	}
	if WriteProtected(filepath.Join(dirLink, "models.json")) {
		t.Error("a neighbour reached through a link must not be protected")
	}
}

// Follows the per-process configuration folder: with another folder set, the old file is no longer the protected one.
func TestFollowsTheConfigurationFolder(t *testing.T) {
	_, first := configFolder(t)
	_, second := configFolder(t)
	if !WriteProtected(second) {
		t.Error("the file in the current folder must be protected")
	}
	if WriteProtected(first) {
		t.Error("a file in a folder this process does not use is not its policy")
	}
}

func TestUserOnlyFilesNamesThePolicy(t *testing.T) {
	_, policy := configFolder(t)
	files := UserOnlyFiles()
	if len(files) != 1 || files[0] != policy {
		t.Errorf("UserOnlyFiles = %v, want [%s]", files, policy)
	}
}
