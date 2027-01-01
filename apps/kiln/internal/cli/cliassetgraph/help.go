package cliassetgraph

import (
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cligen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

// Sizes of kiln help's output.
const (
	helpSearchLimit   = 20  // matches kiln help -search lists
	helpOverviewWidth = 62  // bytes of a core command's summary in the overview
	helpSearchWidth   = 160 // bytes of a match's summary in kiln help -search
)

// HelpCommand is kiln help: the overview with no arguments, every command with -all, the commands that fit a task with -search, or the flags of the command named. It is not in Commands, whose listing it is, but kiln help lists it last. It is set in init, since what it runs refers back to it.
var HelpCommand *cliassemble2.Command

func init() {
	cligen.SetMakers(Lookup)
	HelpCommand = &cliassemble2.Command{
		Name:    "help",
		Args:    "[command [flag or topic] | gen mesh|kit|tex <kind>]",
		Summary: clicore.HelpSummary,
		Define: func(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
			all := fs.Bool("all", false, "list every command, grouped by purpose; with a command, show every flag's full text, as -full does")
			var search, s string
			fs.StringVar(&search, "search", "", "rank the commands by how well they fit a task described in `words`, English or Chinese and as plain as you like, best first")
			fs.StringVar(&s, "s", "", "short for -search: rank the commands for a task described in `words`")
			asJSON := fs.Bool("json", false, "write one JSON document to stdout, also on failure")
			return func(args []string) error {
				query := strings.TrimSpace(strings.Join(append([]string{search, s}, args...), " "))
				switch {
				case search != "" || s != "":
					if *all {
						return clikit.Usagef("-search and -all cannot be combined")
					}
					return helpSearch(a, query, *asJSON)
				case len(args) > 0:
					name, topics := args[0], args[1:]
					if name == clikit.GenCommand && len(args) > 1 {
						n := min(len(args), 3)
						name, topics = strings.Join(args[:n], " "), args[n:]
					}
					return helpCommandUsage(a, name, topics, *all || a.Full, *asJSON)
				}
				return helpList(a, *all, *asJSON)
			}
		},
	}
}

// helpEntry is a command as kiln help -json shows it.
type helpEntry struct {
	Name    string `json:"name"`
	Summary string `json:"summary"`
	// Preferred is the command to run instead, when this one duplicates it.
	Preferred string `json:"preferred,omitempty"`
	// Score is how well a -search match fits the query, higher for a better fit.
	Score float64 `json:"score,omitempty"`
}

// helpGroupDoc is a group of commands as kiln help -json shows it.
type helpGroupDoc struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Count is the number of commands in the group, of which the overview lists the core ones.
	Count    int         `json:"count"`
	Note     string      `json:"note,omitempty"`
	Commands []helpEntry `json:"commands"`
}

// helpListDoc is what kiln help -json and kiln help -all -json write.
type helpListDoc struct {
	clikit.Result
	// All is whether Groups hold every command, or only the core ones with their summaries shortened.
	All bool `json:"all"`
	// Total is the number of commands, help included.
	Total  int            `json:"total"`
	Groups []helpGroupDoc `json:"groups"`
}

// helpSearchDoc is what kiln help -search -json writes.
type helpSearchDoc struct {
	clikit.Result
	Query   string      `json:"query"`
	Matches []helpEntry `json:"matches"`
	clicore.SearchReading
}

// helpFlagDoc is one flag of a command as kiln help <command> -json shows it.
type helpFlagDoc struct {
	Name string `json:"name"`
	// Value names the value the flag takes, "" for a boolean flag.
	Value   string `json:"value,omitempty"`
	Usage   string `json:"usage"`
	Default string `json:"default,omitempty"`
}

// helpUsageDoc is what kiln help <command> -json writes.
type helpUsageDoc struct {
	clikit.Result
	Name    string        `json:"name"`
	Usage   string        `json:"usage"`
	Summary string        `json:"summary"`
	Note    string        `json:"note,omitempty"`
	Flags   []helpFlagDoc `json:"flags"`
}

// helpCommands returns the commands kiln help lists: the table, then help.
func helpCommands() []*cliassemble2.Command {
	return append(Commands[:len(Commands):len(Commands)], HelpCommand)
}

// helpGroups sorts the commands into clicore.HelpGroups: with all, every command of each group in table order, else the core ones in the order of the group's Core; it also returns how many commands each group has.
func helpGroups(all bool) (groups [][]*cliassemble2.Command, counts []int) {
	groups = make([][]*cliassemble2.Command, len(clicore.HelpGroups))
	counts = make([]int, len(clicore.HelpGroups))
	for _, c := range helpCommands() {
		g := clicore.HelpGroupOf(c.Name, c.Summary)
		counts[g]++
		if all {
			groups[g] = append(groups[g], c)
		}
	}
	if !all {
		for g, group := range clicore.HelpGroups {
			for _, name := range group.Core {
				if c := helpLookup(name); c != nil {
					groups[g] = append(groups[g], c)
				}
			}
		}
	}
	return groups, counts
}

// preferredOf returns the command to run instead of the command name, or "" when name duplicates none.
func preferredOf(name string) string {
	if d, ok := clicore.DuplicateOf(name); ok {
		return d.Preferred
	}
	return ""
}

// helpList writes the overview, or with all every command, grouped by purpose.
func helpList(a *cliassemble2.App, all, asJSON bool) error {
	groups, counts := helpGroups(all)
	if asJSON {
		doc := helpListDoc{Result: clikit.Result{Version: clikit.JSONVersion, Command: "help"}, All: all, Total: len(Commands) + 1}
		for g, group := range clicore.HelpGroups {
			gd := helpGroupDoc{ID: group.ID, Title: group.Title, Count: counts[g], Commands: []helpEntry{}}
			if !all {
				gd.Note = group.Note
			}
			for _, c := range groups[g] {
				summary := c.Summary
				if !all {
					summary = clicore.ShortSummary(summary, helpOverviewWidth)
				}
				gd.Commands = append(gd.Commands, helpEntry{Name: c.Name, Summary: summary, Preferred: preferredOf(c.Name)})
			}
			doc.Groups = append(doc.Groups, gd)
		}
		return a.KitIO().Finish(true, &doc, &doc.Result)
	}
	if all {
		printAll(a.Stdout, groups)
	} else {
		printOverview(a.Stdout, groups, counts)
	}
	return nil
}

// printUsage writes the kiln help overview to w: the core commands of each group, then how to find the rest.
func printUsage(w io.Writer) {
	groups, counts := helpGroups(false)
	printOverview(w, groups, counts)
}

// printOverview writes the overview of groups, the core commands of each, to w; counts are the sizes of the groups.
func printOverview(w io.Writer, groups [][]*cliassemble2.Command, counts []int) {
	fmt.Fprintf(w, "usage: kiln <command> [flags] [arguments]\n\nKiln has %d commands, and kiln gen runs %d generators. Most tasks start from these:\n", len(Commands)+1, len(cligen.Catalog))
	width := 0
	for _, g := range groups {
		for _, c := range g {
			width = max(width, len(c.Name))
		}
	}
	for g, group := range clicore.HelpGroups {
		if len(groups[g]) == 0 {
			continue
		}
		fmt.Fprintf(w, "\n%s (%d)\n", group.Title, counts[g])
		for _, c := range groups[g] {
			fmt.Fprintf(w, "  %-*s  %s%s\n", width, c.Name, clicore.ShortSummary(c.Summary, helpOverviewWidth), clicore.PreferenceHint(c.Name))
		}
		if group.Note != "" {
			fmt.Fprintf(w, "  %s\n", group.Note)
		}
	}
	fmt.Fprint(w, `
Find the commands for a task:  kiln help -search "<what you want to do>"
List every command by purpose: kiln help -all
Show how a command is used:    kiln help <command>; -full for every detail
Find a generator:              kiln gen -search "<what to make>"
Add -json for one JSON document.
`)
}

// printAll writes every command of groups with its summary to w, each duplicate pointing at the command to prefer.
func printAll(w io.Writer, groups [][]*cliassemble2.Command) {
	fmt.Fprint(w, "usage: kiln <command> [flags] [arguments]\n")
	for g, group := range clicore.HelpGroups {
		if len(groups[g]) == 0 {
			continue
		}
		fmt.Fprintf(w, "\n%s (%d)\n", group.Title, len(groups[g]))
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		for _, c := range groups[g] {
			fmt.Fprintf(tw, "  %s\t%s%s\n", c.Name, c.Summary, clicore.PreferenceHint(c.Name))
		}
		_ = tw.Flush()
	}
	fmt.Fprintf(w, "\nRun 'kiln help <command>' for a command's flags, or 'kiln help -search \"<task>\"' for the commands that fit a task.\nkiln gen runs %d more generators of meshes, kits and textures: kiln gen -list lists them.\n", len(cligen.Catalog))
}

// helpIndex returns what kiln help -search ranks, with their flags: the commands, then kiln gen's generators.
var helpIndex = sync.OnceValue(func() *clicore.HelpIndex {
	var topics []clicore.HelpTopic
	topic := func(c *cliassemble2.Command, generator bool) {
		fs := flag.NewFlagSet("kiln "+c.Name, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		c.Define(&cliassemble2.App{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard}, fs)
		t := clicore.HelpTopic{Name: c.Name, Summary: c.Summary, Core: clicore.HelpCoreGroup(c.Name) >= 0, Generator: generator}
		fs.VisitAll(func(f *flag.Flag) { t.Flags = append(t.Flags, f.Name) })
		topics = append(topics, t)
	}
	for _, c := range helpCommands() {
		topic(c, false)
	}
	for _, g := range cligen.Catalog {
		topic(g.Named(), true)
	}
	return clicore.NewHelpIndex(topics)
})

// motionSummary is the line of a motion of kiln clip in kiln help -search.
const motionSummary = "Make this motion for a rigged character; kiln clip <motion> -h shows its flags"

// motionOf returns the operation of kiln clip, such as clip wave, that a query of one word names, or "": the word may be a command's or a texture's too, and the summary of clip has no room for every motion it makes.
func motionOf(query string) string {
	words := clicore.ReadSearchQuery(query).Words
	if len(words) != 1 {
		return ""
	}
	for _, op := range slices.Concat(clispatial.ClipGenerated, clispatial.ClipLocomotion) {
		if op == words[0] || op+"s" == words[0] {
			return "clip " + op
		}
	}
	return ""
}

// helpSearch writes the commands that best fit query, best first.
func helpSearch(a *cliassemble2.App, query string, asJSON bool) error {
	index := helpIndex()
	topics := index.Topics
	matches := index.Search(query, helpSearchLimit)
	reading := clicore.ReadingOf(query, "kiln gen -search", index.Unmatched(query), len(matches) > 0)
	motion := motionOf(query)
	if asJSON {
		doc := helpSearchDoc{Result: clikit.Result{Version: clikit.JSONVersion, Command: "help"}, Query: query, Matches: []helpEntry{}, SearchReading: reading}
		for _, m := range matches {
			name := topics[m.Topic].Name
			doc.Matches = append(doc.Matches, helpEntry{Name: name, Summary: topics[m.Topic].Summary, Preferred: preferredOf(name), Score: m.Score})
		}
		if motion != "" {
			top := helpEntry{Name: motion, Summary: motionSummary, Score: 1}
			if len(doc.Matches) > 0 {
				top.Score = doc.Matches[0].Score
			}
			doc.Matches = slices.Insert(doc.Matches, 0, top)
			doc.Matches = doc.Matches[:min(len(doc.Matches), helpSearchLimit)]
		}
		return a.KitIO().Finish(true, &doc, &doc.Result)
	}
	if len(matches) == 0 && motion == "" {
		fmt.Fprintf(a.Stdout, "No command matches %s. Try other words, or list every command with kiln help -all.\n", reading.Title(query))
		reading.WriteNote(a.Stdout)
		return nil
	}
	fmt.Fprintf(a.Stdout, "Commands for %s, best first:\n", reading.Title(query))
	tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
	if motion != "" {
		fmt.Fprintf(tw, "  %s\t%s\n", motion, motionSummary)
		matches = matches[:min(len(matches), helpSearchLimit-1)]
	}
	for _, m := range matches {
		name := topics[m.Topic].Name
		fmt.Fprintf(tw, "  %s\t%s%s\n", name, clicore.CutSummary(topics[m.Topic].Summary, helpSearchWidth), clicore.PreferenceHint(name))
	}
	_ = tw.Flush()
	fmt.Fprintf(a.Stdout, "\nRun 'kiln help <command>' for a command's flags. To make an asset from nothing: %s\n", reading.Next)
	reading.WriteNote(a.Stdout)
	return nil
}

// helpLookup returns the command called name, help and kiln gen's generators, such as gen mesh barrel, included, or nil.
func helpLookup(name string) *cliassemble2.Command {
	if name == HelpCommand.Name {
		return HelpCommand
	}
	if f := strings.Fields(name); len(f) == 3 && f[0] == clikit.GenCommand {
		if g := cligen.Lookup(f[1], f[2]); g != nil {
			return g.Named()
		}
		return nil
	}
	return Lookup(name)
}

// helpCommandUsage writes the help of the command name as its -h does: its usage line, summary, the command to prefer and its flags, all in full with full, or only those topics name.
func helpCommandUsage(a *cliassemble2.App, name string, topics []string, full, asJSON bool) error {
	c := helpLookup(name)
	if c == nil {
		if f := strings.Fields(name); len(f) > 1 && f[0] == clikit.GenCommand {
			if err := cligen.UnknownOperation(f[1]); err != nil {
				return err
			}
			if !cligen.IsFamily(f[1]) {
				return clikit.Usagef("kiln gen has no family %q; its families are %s", f[1], strings.Join(cligen.Families, ", "))
			}
			if _, rest, err := cligen.Resolve(f[1:]); err != nil {
				return err
			} else if len(rest) > 0 {
				return clikit.Usagef("name one generator, not %q after it", strings.Join(rest, " "))
			}
		}
		return unknownCommand(name, nil)
	}
	if !asJSON {
		fs := cliassemble2.NewFlagSet(c, a.Stdout)
		c.Define(a, fs)
		if !clikit.WriteHelp(a.Stdout, c.Kit(a), fs, full, topics) {
			return clikit.Usagef("no flag or group of kiln %s matches %q; kiln help %s lists them", name, strings.Join(topics, " "), name)
		}
		return nil
	}
	fs := flag.NewFlagSet("kiln "+c.Name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	c.Define(&cliassemble2.App{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard}, fs)
	doc := helpUsageDoc{Result: clikit.Result{Version: clikit.JSONVersion, Command: "help"}, Name: c.Name, Usage: c.Usage(fs), Summary: c.Summary, Note: c.HelpNote(), Flags: []helpFlagDoc{}}
	fs.VisitAll(func(f *flag.Flag) {
		value, usage := flag.UnquoteUsage(f)
		def := f.DefValue
		if def == "false" && value == "" {
			def = ""
		}
		doc.Flags = append(doc.Flags, helpFlagDoc{Name: f.Name, Value: value, Usage: usage, Default: def})
	})
	return a.KitIO().Finish(true, &doc, &doc.Result)
}
