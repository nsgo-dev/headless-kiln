package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// checkManyResult is the JSON document kiln check writes for several files: every file's findings together, and each file's outcome.
type checkManyResult struct {
	result
	Files []checkFileResult `json:"files"`
}

// checkFileResult is one file of a kiln check over several files.
type checkFileResult struct {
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
func checkFiles(args []string) (files []string, many bool, err error) {
	if len(args) == 0 {
		return nil, false, usagef("check takes a scene or model file, several, or a directory")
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
			if isSceneFileName(p) || isModelFile(p) || animclipedit.IsGraphFile(p) {
				found = append(found, p)
			}
			return nil
		})
		if err != nil {
			return nil, false, err
		}
		if len(found) == 0 {
			return nil, false, usagef("%s holds no scene (*.scene.yaml), model or animation graph (*.animgraph.yaml) file", arg)
		}
		files = append(files, found...)
	}
	return files, many, nil
}

// checkMany checks each of files with checkOne as kiln check checks one file, and reports them together: every file's findings, a line per file with problems and a total, or one JSON document with each file's outcome. A file that cannot be checked at all, such as one a flag does not apply to, is an error finding of its own rather than the end of the run.
func checkMany(a *app, c *common, files []string, checkOne func(a *app, path string) error) error {
	asJSON := c.json
	c.json = true
	defer func() { c.json = asJSON }()
	doc := checkManyResult{result: result{Version: jsonVersion, Command: "check", Diagnostics: []diag.Diagnostic{}}, Files: []checkFileResult{}}
	for _, path := range files {
		var out bytes.Buffer
		sub := *a
		sub.stdout = &out
		runErr := checkOne(&sub, path)
		fr := checkFileResult{File: path}
		var one result
		if out.Len() > 0 && json.Unmarshal(out.Bytes(), &one) == nil {
			doc.Diagnostics = append(doc.Diagnostics, one.Diagnostics...)
			for _, d := range one.Diagnostics {
				switch d.Severity {
				case diag.Error:
					fr.Errors++
				case diag.Warning:
					fr.Warnings++
				}
			}
			fr.Error = one.Error
		}
		if runErr != nil && !errors.Is(runErr, errReported) {
			fr.Error = runErr.Error()
		}
		if fr.Error != "" {
			fr.Errors++
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Error, Code: "check-file", File: path, Message: fr.Error})
		}
		fr.OK = fr.Errors == 0
		doc.Files = append(doc.Files, fr)
	}
	return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
		failed := 0
		for _, f := range doc.Files {
			if !f.OK {
				failed++
			}
		}
		fmt.Fprintf(w, "checked %d files: %d with errors\n", len(doc.Files), failed)
	})
}
