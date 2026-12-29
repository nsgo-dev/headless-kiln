package main

import (
	"os/exec"
	"strings"
	"testing"
)

// TestNoTextTemplate keeps text/template and html/template out of kiln: they look methods up by name, so the linker would keep every exported method the program can reach and grow the binary by 18 MB. internal/fx/shadertemplate takes their place.
func TestNoTextTemplate(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-f", `{{$p := .ImportPath}}{{range .Imports}}{{$p}} {{.}}{{"\n"}}{{end}}`, ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(out)) {
		if pkg, imp, _ := strings.Cut(strings.TrimSpace(line), " "); imp == "text/template" || imp == "html/template" {
			t.Errorf("%s imports %s; use internal/fx/shadertemplate", pkg, imp)
		}
	}
}
