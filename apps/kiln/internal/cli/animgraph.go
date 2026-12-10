package cli

import (
	"flag"
	"os"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim"
)

// graphSettings is the repeatable -set flag of kiln clip graph.
type graphSettings []anim.GraphSetting

func (s *graphSettings) String() string {
	var parts []string
	for _, v := range *s {
		parts = append(parts, v.Name)
	}
	return strings.Join(parts, ",")
}

func (s *graphSettings) Set(v string) error {
	set, err := anim.ParseGraphSetting(v)
	if err != nil {
		return err
	}
	*s = append(*s, set)
	return nil
}

// checkGraph is kiln check of an NSGo Game animation graph: the graph validated against its model as game check does, with its findings located in the graph file.
func checkGraph(a *app, fs *flag.FlagSet, c *common, path string) error {
	var bad []string
	fs.Visit(func(f *flag.Flag) {
		if f.Name != "json" {
			bad = append(bad, "-"+f.Name)
		}
	})
	if len(bad) > 0 {
		return usagef("%s is an animation graph, which check validates against its model and takes only -json; %s apply to scenes and models", path, strings.Join(bad, ", "))
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	_, _, ds := anim.CheckGraph(path, data, "")
	doc := checkResult{result: result{Version: jsonVersion, Command: "check", Diagnostics: ds}, Scene: path}
	return a.finishReport(c.json, &doc, &doc.result, nil)
}
