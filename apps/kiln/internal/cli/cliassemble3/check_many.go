package cliassemble3

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// checkMany checks each of files with checkOne as kiln check checks one file, and reports them together: every file's findings, a line per file with problems and a total, or one JSON document with each file's outcome. A file that cannot be checked at all, such as one a flag does not apply to, is an error finding of its own rather than the end of the run.
func checkMany(a *cliassemble2.App, c *clicore.Common, files []string, checkOne func(a *cliassemble2.App, path string) error) error {
	asJSON := c.Json
	c.Json = true
	defer func() { c.Json = asJSON }()
	doc := clispatial.CheckManyResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "check", Diagnostics: []diag.Diagnostic{}}, Files: []clispatial.CheckFileResult{}}
	for _, path := range files {
		var out bytes.Buffer
		sub := *a
		sub.Stdout = &out
		sub.OnResult = nil // the merged result below is the run's
		runErr := checkOne(&sub, path)
		fr := clispatial.CheckFileResult{File: path}
		var one struct {
			clicore.JSONResult
			clispatial.CheckCoverage
		}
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
			doc.AddCoverage(path, one.CheckCoverage)
		}
		if runErr != nil && !errors.Is(runErr, clicore.ErrReported) {
			fr.Error = runErr.Error()
		}
		if fr.Error != "" {
			fr.Errors++
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Error, Code: "check-file", File: path, Message: fr.Error})
		}
		fr.OK = fr.Errors == 0
		doc.Files = append(doc.Files, fr)
	}
	err := a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
		failed := 0
		for _, f := range doc.Files {
			if !f.OK {
				failed++
			}
		}
		fmt.Fprintf(w, "checked %d files: %d with errors\n", len(doc.Files), failed)
	})
	if err == nil && !asJSON {
		var coverages []clispatial.CheckCoverage
		for _, m := range doc.Models {
			coverages = append(coverages, m.CheckCoverage)
		}
		clispatial.WriteCoverage(a.Stdout, doc.Diagnostics, coverages...)
	}
	return err
}
