package clispatial

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
)

// checkManyResult is the JSON document kiln check writes for several files: every file's findings together, and each file's outcome.
type CheckManyResult struct {
	clicore.JSONResult
	Files []CheckFileResult `json:"files"`
	// Models are the models that loaded, grouped by what was checked on them and what was not.
	Models []CheckedModels `json:"models,omitempty"`
}

// CheckedModels are models of a kiln check over several files that were checked for the same things.
type CheckedModels struct {
	Files []string `json:"files"`
	CheckCoverage
}

// AddCoverage records what was checked on the model at path; c is empty for a scene and a file that did not load.
func (r *CheckManyResult) AddCoverage(path string, c CheckCoverage) {
	if len(c.Checked) == 0 {
		return
	}
	for i := range r.Models {
		if m := &r.Models[i]; slices.Equal(m.Checked, c.Checked) && slices.Equal(m.NotChecked, c.NotChecked) {
			m.Files = append(m.Files, path)
			return
		}
	}
	r.Models = append(r.Models, CheckedModels{Files: []string{path}, CheckCoverage: c})
}

// checkFileResult is one file of a kiln check over several files.
type CheckFileResult struct {
	File     string `json:"file"`
	OK       bool   `json:"ok"`
	Errors   int    `json:"errors"`
	Warnings int    `json:"warnings"`
	// Error is why the file could not be checked at all, such as a flag it does not take.
	Error string `json:"error,omitempty"`
}

// isSceneFileName reports whether path is named as a scene file, *.scene.yaml.
func isSceneFileName(path string) bool {
	l := strings.ToLower(path)
	return strings.HasSuffix(l, ".scene.yaml") || strings.HasSuffix(l, ".scene.yml")
}

// checkFiles expands kiln check's arguments: a file stands for itself, and a directory for every scene, model and animation graph file under it, in lexical order, skipping directories whose names start with a dot. many is whether the arguments name more than one file or any directory, which kiln check reports together.
func CheckFiles(args []string) (files []string, many bool, err error) {
	if len(args) == 0 {
		return nil, false, clicore.Usagef("check takes a scene or model file, several, or a directory")
	}
	many = len(args) > 1
	for _, arg := range args {
		info, err := os.Stat(arg)
		if err != nil || !info.IsDir() {
			// A missing file is the single-file check's to report.
			files = append(files, arg)
			continue
		}
		many = true
		var found []string
		err = filepath.WalkDir(arg, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if p != arg && strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			// A directory gives only the models a scene loads as they are: .map, .ply and the other files kiln converts share their extensions with other tools' files, such as source maps and point clouds.
			if isSceneFileName(p) || (IsModelFile(p) && !clicore.IsConvertedModel(p)) || animclipedit.IsGraphFile(p) {
				found = append(found, p)
			}
			return nil
		})
		if err != nil {
			return nil, false, err
		}
		if len(found) == 0 {
			return nil, false, clicore.Usagef("%s holds no scene (*.scene.yaml), model or animation graph (*.animgraph.yaml) file", arg)
		}
		files = append(files, found...)
	}
	return files, many, nil
}
