package pathguard

import (
	"fmt"
	"path/filepath"
	"strings"

	configcore "github.com/digital-michael/config-core"
)

// UserOnlyFiles are the files only the person running the program changes. They are looked up at each call, so a per-process
// configuration folder is honoured.
func UserOnlyFiles() []string {
	var files []string
	if f, err := configcore.Default().FeaturesFile(); err == nil {
		files = append(files, f)
	}
	return files
}

// Canonical resolves symlinks as far as the path exists, so a link into a protected place is seen for what it is, and a path that
// does not exist yet (a write target) is judged by where it would be.
func Canonical(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	rest := ""
	cur := abs
	for {
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(real, rest)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return abs
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}

// WriteProtected reports whether changing p could change a user-only file: p is that file, lies inside it, or is a folder that holds it.
func WriteProtected(p string) bool {
	c := Canonical(p)
	for _, f := range UserOnlyFiles() {
		pf := Canonical(f)
		if c == pf || strings.HasPrefix(c, pf+string(filepath.Separator)) || strings.HasPrefix(pf, c+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// CheckWrite returns an error telling a model why it cannot change p, or nil.
func CheckWrite(p string) error {
	if WriteProtected(p) {
		return fmt.Errorf("blocked: %q is, or holds, a file only the user changes (the feature policy); a tool cannot write or delete it", p)
	}
	return nil
}
