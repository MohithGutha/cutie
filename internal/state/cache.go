package state

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// CachePath is a file in cutie's cache folder, e.g. ~/Library/Caches/cutie/prs.json.
// Everything there is a copy of what GitHub or a tracker said last and can be deleted.
func CachePath(name string) string {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "cutie", name)
}

// LoadCache decodes a cache file into v and reports whether it could. A missing or damaged
// file is not worth an error: the next refresh writes a new one.
func LoadCache(path string, v any) bool {
	b, err := os.ReadFile(path)
	return err == nil && json.Unmarshal(b, v) == nil
}

// SaveCache replaces a cache file. It is readable by you only, since it holds private PRs,
// and swapped in whole, so another cutie never reads half of it.
func SaveCache(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".tmp-*") // created with mode 0600
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}
