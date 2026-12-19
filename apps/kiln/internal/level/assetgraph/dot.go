package assetgraph

import (
	"fmt"
	"io"
	"strings"
)

// WriteDOT writes r as a Graphviz digraph: roots bold, unused files grey, missing references as dashed red edges to the paths they name.
func WriteDOT(w io.Writer, r *Report) error {
	q := dotQuote
	roots := map[string]bool{}
	for _, p := range r.Roots {
		roots[p] = true
	}
	fmt.Fprintln(w, "digraph assets {")
	fmt.Fprintln(w, "  rankdir=LR;")
	fmt.Fprintln(w, "  node [shape=box, fontname=\"Helvetica\", fontsize=10];")
	fmt.Fprintln(w, "  edge [fontname=\"Helvetica\", fontsize=8];")
	for _, f := range r.Files {
		attrs := ""
		switch {
		case roots[f.Path]:
			attrs = ", style=bold"
		case !f.Used:
			attrs = ", style=filled, fillcolor=\"#dddddd\", fontcolor=\"#666666\""
		}
		fmt.Fprintf(w, "  %s [label=%s%s];\n", q(f.Path), q(f.Path+"\n"+FormatBytes(f.Bytes)), attrs)
	}
	missing := map[string]bool{}
	for _, m := range r.Missing {
		to := m.Target
		if to == "" {
			to = m.Value
		}
		if !missing[to] {
			missing[to] = true
			fmt.Fprintf(w, "  %s [style=dashed, color=red, fontcolor=red];\n", q("missing:"+to))
		}
	}
	files := map[string]bool{}
	for _, f := range r.Files {
		files[f.Path] = true
	}
	for _, e := range r.Edges {
		from := e.From
		if !files[from] {
			from = "missing:" + from
		}
		fmt.Fprintf(w, "  %s -> %s [label=%s];\n", q(from), q(e.To), q(e.Field))
	}
	for _, m := range r.Missing {
		to := m.Target
		if to == "" {
			to = m.Value
		}
		fmt.Fprintf(w, "  %s -> %s [label=%s, style=dashed, color=red];\n", q(m.File), q("missing:"+to), q(m.Field))
	}
	_, err := fmt.Fprintln(w, "}")
	return err
}

// FormatBytes writes n in B, KiB or MiB.
func FormatBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

// dotQuote writes s as a DOT quoted string.
func dotQuote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(s) + `"`
}
