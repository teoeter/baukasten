// Package guard detects changes to the files an agent must not touch: the
// installed packages, the factory definition and the records of the run. An
// agent that could edit them could change what judges its own work.
package guard

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Protected lists the workspace paths no agent may change. A trailing slash
// marks a directory, which is protected with everything below it.
var Protected = []string{
	"apm_modules/",
	"apm.lock.yaml",
	"apm.yml",
	"factory.yaml",
	"runner.yaml",
	".factory/",
	".claude/",
}

// Snapshot maps every file under a set of protected paths to a hash of its
// content. Keys are slash-separated paths relative to the workspace.
type Snapshot map[string]string

// Take hashes every file under paths. A path that does not exist adds
// nothing, so a file created later shows up in Diff. A symbolic link is
// recorded by its target and not followed.
func Take(workspace string, paths []string) (Snapshot, error) {
	snap := Snapshot{}
	for _, p := range paths {
		root := filepath.Join(workspace, filepath.FromSlash(strings.TrimSuffix(p, "/")))
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(workspace, path)
			if err != nil {
				return err
			}
			sum, err := hash(path, d)
			if err != nil {
				return err
			}
			snap[filepath.ToSlash(rel)] = sum
			return nil
		})
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	return snap, nil
}

func hash(path string, d fs.DirEntry) (string, error) {
	h := sha256.New()
	if d.Type()&fs.ModeSymlink != 0 {
		target, err := os.Readlink(path)
		if err != nil {
			return "", err
		}
		io.WriteString(h, "link:"+target)
		return hex.EncodeToString(h.Sum(nil)), nil
	}
	if !d.Type().IsRegular() {
		io.WriteString(h, "special:"+d.Type().String())
		return hex.EncodeToString(h.Sum(nil)), nil
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Diff returns the paths that were changed, added or removed between two
// snapshots, sorted.
func Diff(before, after Snapshot) []string {
	changed := map[string]bool{}
	for path, sum := range before {
		if other, ok := after[path]; !ok || other != sum {
			changed[path] = true
		}
	}
	for path := range after {
		if _, ok := before[path]; !ok {
			changed[path] = true
		}
	}
	return slices.Sorted(maps.Keys(changed))
}
