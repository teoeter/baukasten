// Package usecase finds use case ids: in the names of the files that define
// them and in the text of the files that must name them.
package usecase

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	fileID = regexp.MustCompile(`^UC-\d{3}`)
	anyID  = regexp.MustCompile(`\bUC-\d{3}\b`)
)

// Dir is where a workspace keeps its use cases.
const Dir = "specs/use-cases/"

// Defined splits a check's artifacts into the use case files, keyed by the
// id their file name starts with, and all other files.
func Defined(artifacts []string) (useCases map[string]string, others []string) {
	useCases = map[string]string{}
	for _, artifact := range artifacts {
		if strings.HasPrefix(artifact, Dir) {
			if id := fileID.FindString(path.Base(artifact)); id != "" {
				useCases[id] = artifact
			}
			continue
		}
		others = append(others, artifact)
	}
	return useCases, others
}

// Named returns every use case id that appears in the given files.
func Named(workspace string, files []string) (map[string]bool, error) {
	named := map[string]bool{}
	for _, file := range files {
		content, err := os.ReadFile(filepath.Join(workspace, filepath.FromSlash(file)))
		if err != nil {
			return nil, err
		}
		for _, id := range anyID.FindAllString(string(content), -1) {
			named[id] = true
		}
	}
	return named, nil
}
