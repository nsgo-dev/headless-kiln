package clikit

import (
	"flag"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// Guide says what -h shows of a command whose full help is long: the examples that cover its usual use, the flags people use and the groups of the others. -h -full and the command reference show every flag's full text whatever the guide holds.
type Guide struct {
	// About replaces the summary when that lists everything the command can do; one or two sentences.
	About string
	// Examples are command lines, each optionally followed by "  # " and what it is for.
	Examples []string
	// Common are the flags most runs use, in the order -h lists them, a name such as "o" or, when the first clause of the flag's usage does not say it best, "o: what it does".
	Common []string
	// Groups hold the other flags. A flag in no group and not in Common is listed under Other.
	Groups []FlagGroup
}

// FlagGroup is a set of flags -h lists by name under one title, and explains when asked for the title's words: kiln render -h shadows.
type FlagGroup struct {
	Title string
	// Flags are the names of the flags, separated by spaces.
	Flags string
}

const (
	// longHelp is the size in bytes above which -h shortens a command's help.
	longHelp = 3000
	// shortFlagWidth is the most bytes of a flag's usage a line of the short help holds.
	shortFlagWidth = 88
	// fullTopicFlags is how many flags a topic may name for each to be explained in full; more are listed on one line each.
	fullTopicFlags = 12
	// helpWidth is where the lines that list flags by name wrap.
	helpWidth = 118
)

// WriteHelp writes the help of c, whose flags fs holds, to w: with full or when it is short anyway everything, as the command reference has it; else its examples, its usual flags and the names of the others. topics, such as shadows, spp or an operation of the command, narrow it to the flags they name, explained; it reports whether they named any.
func WriteHelp(w io.Writer, c *Command, fs *flag.FlagSet, full bool, topics []string) bool {
	if len(topics) > 0 {
		flags := topicFlags(c, fs, topics)
		if len(flags) == 0 {
			return false
		}
		writeTopic(w, c, fs, flags, topics, full)
		return true
	}
	var b strings.Builder
	writeFullHelp(&b, c, fs)
	if full || b.Len() <= longHelp {
		_, _ = io.WriteString(w, b.String())
		return true
	}
	writeShortHelp(w, c, fs)
	return true
}

// writeFullHelp writes c's usage line, summary and note, then every flag with its whole usage.
func writeFullHelp(w io.Writer, c *Command, fs *flag.FlagSet) {
	writeHelpHead(w, c, UsageLine(c, fs), c.Summary)
	if hasFlags(fs) {
		fmt.Fprint(w, "\nFlags:\n")
		printFlags(w, fs)
	}
}

func writeHelpHead(w io.Writer, c *Command, usage, about string) {
	fmt.Fprintf(w, "usage: %s\n\n%s.\n", usage, strings.TrimSuffix(about, "."))
	if c.Note != "" {
		fmt.Fprintf(w, "\n%s\n", c.Note)
	}
}

// writeShortHelp writes what most runs of c need: its examples and usual flags, then the other flags by name, or, without a guide, every flag on a line of its own.
func writeShortHelp(w io.Writer, c *Command, fs *flag.FlagSet) {
	g := c.Guide
	if g == nil {
		g = &Guide{}
	}
	about := g.About
	if about == "" {
		about = c.Summary
	}
	writeHelpHead(w, c, shortLists(UsageLine(c, fs), 6, 3, true), about)
	if len(g.Examples) > 0 {
		fmt.Fprint(w, "\nExamples:\n")
		for _, e := range g.Examples {
			fmt.Fprintf(w, "  %s\n", e)
		}
	}
	listed := map[string]bool{}
	var lines [][2]string
	add := func(name, text string) {
		if f := fs.Lookup(name); f != nil && !listed[name] {
			listed[name] = true
			lines = append(lines, flagLine(f, text))
		}
	}
	for _, common := range g.Common {
		name, text, _ := strings.Cut(common, ": ")
		add(name, text)
	}
	if len(g.Common) == 0 {
		fmt.Fprint(w, "\nFlags:\n")
		fs.VisitAll(func(f *flag.Flag) { add(f.Name, "") })
		writeFlagLines(w, lines)
		fmt.Fprintf(w, "\nkiln %s -h <flag> explains one in full, -h %s all.\n", c.Name, diag.FullFlag)
		return
	}
	fmt.Fprint(w, "\nUsual flags:\n")
	writeFlagLines(w, lines)
	fmt.Fprint(w, "\nOther flags:\n")
	for _, group := range g.Groups {
		var names []string
		for _, name := range strings.Fields(group.Flags) {
			if fs.Lookup(name) != nil && !listed[name] {
				listed[name] = true
				names = append(names, "-"+name)
			}
		}
		writeNames(w, group.Title, names)
	}
	var other []string
	fs.VisitAll(func(f *flag.Flag) {
		if !listed[f.Name] {
			other = append(other, "-"+f.Name)
		}
	})
	writeNames(w, "Other", other)
	topic := "<flag>"
	if len(g.Groups) > 0 {
		word, _, _ := strings.Cut(strings.ToLower(g.Groups[0].Title), " ")
		topic = "<flag or group>, such as -h " + strings.TrimRight(word, ",") + ","
	}
	fmt.Fprintf(w, "\nkiln %s -h %s explains them, -h %s everything.\n", c.Name, topic, diag.FullFlag)
}

// common returns what the guide says of the flag name, or "" when it leaves that to the flag's usage; g may be nil.
func (g *Guide) common(name string) string {
	if g == nil {
		return ""
	}
	for _, c := range g.Common {
		if n, text, _ := strings.Cut(c, ": "); n == name {
			return text
		}
	}
	return ""
}

// writeNames writes title and names on lines of at most helpWidth bytes, nothing when there are no names.
func writeNames(w io.Writer, title string, names []string) {
	if len(names) == 0 {
		return
	}
	line := "  " + title + ":"
	for _, name := range names {
		if len(line)+1+len(name) > helpWidth {
			fmt.Fprintln(w, line)
			line = "   "
		}
		line += " " + name
	}
	fmt.Fprintln(w, line)
}

// flagLine is f in the short help: its name with the value it takes, and text or else the first clause of its usage, with the default.
func flagLine(f *flag.Flag, text string) [2]string {
	name, usage := flag.UnquoteUsage(f)
	if text == "" {
		text = ShortUsage(usage)
	}
	head := "-" + f.Name
	if name != "" {
		head += " " + name
	}
	if !strings.Contains(text, "default") {
		if i := strings.Index(usage, "(default "); i >= 0 {
			if stated, _, ok := strings.Cut(usage[i:], ")"); ok && len(stated) < 40 {
				text += " " + stated + ")"
			}
		} else if def := DefaultText(f); def != "" {
			text += " (default " + def + ")"
		}
	}
	return [2]string{head, text}
}

// writeFlagLines writes lines as two columns, the second right after a first that is too wide for its column.
func writeFlagLines(w io.Writer, lines [][2]string) {
	width := 0
	for _, l := range lines {
		if len(l[0]) <= 20 {
			width = max(width, len(l[0]))
		}
	}
	for _, l := range lines {
		fmt.Fprintf(w, "  %-*s  %s\n", width, l[0], l[1])
	}
}

// ShortUsage returns the first clause of a flag's usage, at most shortFlagWidth bytes of it: up to a semicolon, a parenthesis or the end of a sentence, else to the last colon, comma or word that fits.
func ShortUsage(usage string) string {
	usage = strings.ReplaceAll(usage, "\n", " ")
	end := len(usage)
	for _, stop := range []string{"; ", " (", ". "} {
		if i := strings.Index(usage, stop); i >= 16 && i < end {
			end = i
		}
	}
	if end <= shortFlagWidth {
		short := strings.TrimRight(usage[:end], " .,;:")
		if strings.HasPrefix(usage[end:], " (") {
			// A parenthesis inside a list, as in raster (fast), pathtrace, must not read as its end.
			if _, after, ok := strings.Cut(usage[end:], ")"); ok && (strings.HasPrefix(after, ",") || strings.HasPrefix(after, " or ")) {
				short += ", ..."
			}
		}
		return short
	}
	for _, stop := range []string{": ", ", "} {
		if i := strings.LastIndex(usage[:shortFlagWidth-5], stop); i >= 24 {
			short := strings.TrimRight(usage[:i], " .,;:")
			if stop == ", " {
				// A list cut short must not read as the whole of it.
				short += ", ..."
			}
			return short
		}
	}
	cut := strings.LastIndexByte(usage[:shortFlagWidth-3], ' ')
	if cut <= 0 {
		for cut = shortFlagWidth - 3; cut > 0 && !utf8.RuneStart(usage[cut]); cut-- {
		}
	}
	short := usage[:cut]
	if i := strings.LastIndex(short, " ("); i >= 16 && !strings.Contains(short[i:], ")") {
		// Half a parenthesis says less than none.
		return strings.TrimRight(short[:i], " .,;:")
	}
	return strings.TrimRight(short, " .,;:") + "..."
}

// topicFlags returns the flags of fs that topics name, in order: a topic is a flag's name, a word of a group's title, a word of flags' names or of the operations that take them, or, when it is none of those, a word of their usage.
func topicFlags(c *Command, fs *flag.FlagSet, topics []string) []*flag.Flag {
	var out []*flag.Flag
	add := func(f *flag.Flag) {
		if f != nil && !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	for _, topic := range topics {
		topic = strings.ToLower(strings.TrimLeft(topic, "-"))
		if topic == "" {
			continue
		}
		if f := fs.Lookup(topic); f != nil {
			add(f)
			// kiln clip graph has the flag -graph too, and more flags for that operation.
			if !takesOperation(fs, topic) {
				continue
			}
		}
		before := len(out)
		if c.Guide != nil {
			for _, g := range c.Guide.Groups {
				if hasWord(g.Title, topic) {
					for _, name := range strings.Fields(g.Flags) {
						add(fs.Lookup(name))
					}
				}
			}
		}
		fs.VisitAll(func(f *flag.Flag) {
			if _, ok := operationText(f.Usage, topic); ok || hasWord(f.Name, topic) {
				add(f)
			}
		})
		if len(out) > before {
			continue
		}
		fs.VisitAll(func(f *flag.Flag) {
			if hasWord(f.Usage, topic) {
				add(f)
			}
		})
	}
	return out
}

// operationUse is what a flag's usage says of some operations of its command: their names and the text after them.
type operationUse struct {
	names []string
	text  string
}

// operations returns the parts of a flag's usage that start with the operations they are for, as those of kiln clip's -cycles do: "walk, run: N cycles of two steps; quadruped: N gait cycles". It is nil for a flag of every operation, whose first part names none, and for those of a command without operations.
func operations(usage string) []operationUse {
	var out []operationUse
	clauses := 0
	for clause := range strings.SplitSeq(usage, "; ") {
		if clauses++; clauses == 2 && out == nil {
			return nil
		}
		before, text, ok := strings.Cut(clause, ": ")
		if !ok {
			continue
		}
		var names []string
		for item := range strings.SplitSeq(strings.NewReplacer(" and ", ", ", " or ", ", ").Replace(before), ", ") {
			// An operation may come with a flag that narrows it, as in join -match position; two plain words, as in bone map, are no operation.
			words := strings.Fields(item)
			if len(words) == 0 || !isOperation(words[0]) || len(words) > 1 && !strings.HasPrefix(words[1], "-") {
				names = nil
				break
			}
			names = append(names, words[0])
		}
		if len(names) > 0 {
			out = append(out, operationUse{names, text})
		}
	}
	return out
}

// isOperation reports whether word is written as operations are: small letters, digits, _ and -, a letter first.
func isOperation(word string) bool {
	return word[0] >= 'a' && word[0] <= 'z' && !strings.ContainsFunc(word, func(r rune) bool {
		return r != '_' && r != '-' && (r < 'a' || r > 'z') && (r < '0' || r > '9')
	})
}

// operationText returns what a flag's usage says of operation, and whether it names it.
func operationText(usage, operation string) (string, bool) {
	for _, use := range operations(usage) {
		if slices.Contains(use.names, strings.ToLower(operation)) {
			return use.text, true
		}
	}
	return "", false
}

// takesOperation reports whether word is an operation that some flag of fs says it is for.
func takesOperation(fs *flag.FlagSet, word string) bool {
	takes := false
	fs.VisitAll(func(f *flag.Flag) {
		_, ok := operationText(f.Usage, word)
		takes = takes || ok
	})
	return takes
}

// hasWord reports whether word is one of the words of s, ignoring case and a plural s.
func hasWord(s, word string) bool {
	word = strings.TrimSuffix(word, "s")
	return slices.ContainsFunc(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) }), func(w string) bool {
		return strings.TrimSuffix(w, "s") == word
	})
}

// writeTopic writes the usage line of c and flags, those topics name, in full when they are few, then, when a topic is an operation, the names of those every operation takes.
func writeTopic(w io.Writer, c *Command, fs *flag.FlagSet, flags []*flag.Flag, topics []string, full bool) {
	fmt.Fprintf(w, "usage: %s\n\n", shortLists(UsageLine(c, fs), 6, 3, false))
	if full || len(flags) <= fullTopicFlags {
		shown := flag.NewFlagSet(fs.Name(), flag.ContinueOnError)
		for _, f := range flags {
			shown.Var(f.Value, f.Name, f.Usage)
			shown.Lookup(f.Name).DefValue = f.DefValue
		}
		printFlags(w, shown)
		writeSharedFlags(w, c, fs, flags, topics)
		return
	}
	lines := make([][2]string, len(flags))
	for i, f := range flags {
		text := ""
		// Of an operation's flag only what it does there is told, without the operations it names in front.
		_, usage := flag.UnquoteUsage(f)
		for _, topic := range topics {
			if use, ok := operationText(usage, topic); ok {
				text = ShortUsage(use)
				break
			}
		}
		lines[i] = flagLine(f, text)
	}
	writeFlagLines(w, lines)
	writeSharedFlags(w, c, fs, flags, topics)
	fmt.Fprintf(w, "\nkiln %s -h <flag> explains one in full, -h %s all.\n", c.Name, diag.FullFlag)
}

// writeSharedFlags names the flags of c that no operation keeps to itself, such as -o and -name of kiln clip, when one of topics is an operation: they are not among flags, and a call without them is seldom right.
func writeSharedFlags(w io.Writer, c *Command, fs *flag.FlagSet, flags []*flag.Flag, topics []string) {
	if !slices.ContainsFunc(topics, func(t string) bool { return takesOperation(fs, t) }) {
		return
	}
	var names []string
	fs.VisitAll(func(f *flag.Flag) {
		if !slices.Contains(flags, f) && operations(f.Usage) == nil {
			names = append(names, "-"+f.Name)
		}
	})
	if len(names) > 0 {
		fmt.Fprintln(w)
		writeNames(w, "Not tied to one operation of kiln "+c.Name, names)
	}
}

// hasFlags reports whether fs has any flag.
func hasFlags(fs *flag.FlagSet) bool {
	has := false
	fs.VisitAll(func(*flag.Flag) { has = true })
	return has
}

// FullArgument takes -full, which every command has without defining it, out of args and reports whether it was there.
func FullArgument(args []string) ([]string, bool) {
	full := false
	out := make([]string, 0, len(args))
	for i, arg := range args {
		if arg == "--" {
			return append(out, args[i:]...), full
		}
		if name, value, _ := strings.Cut(arg, "="); name == diag.FullFlag || name == "-"+diag.FullFlag {
			on, err := strconv.ParseBool(value)
			full = on || err != nil
			continue
		}
		out = append(out, arg)
	}
	return out, full
}

// helpRequest reads args, the arguments of a run that asked for help: whether -all asks for all of it, as -full does, the first one when it may be an operation of the command, as in kiln clip walk -h, and the words after -h, which name what to explain. Any other word before -h is an argument of the call it was put behind and says nothing about the help.
func helpRequest(args []string) (all bool, operation string, after []string) {
	seen := false
	for i, arg := range args {
		switch name := strings.TrimLeft(arg, "-"); {
		case strings.HasPrefix(arg, "-") && (name == "h" || name == "help"):
			seen = true
		case strings.HasPrefix(arg, "-") && name == "all":
			all = true
		case seen:
			after = append(after, arg)
		case i == 0 && !strings.HasPrefix(arg, "-"):
			operation = arg
		}
	}
	return all, operation, after
}

// writeRequestedHelp answers a run of c with -h among args.
func writeRequestedHelp(w io.Writer, c *Command, fs *flag.FlagSet, args []string, full bool) {
	all, operation, after := helpRequest(args)
	full = full || all
	if len(after) > 0 {
		if WriteHelp(w, c, fs, full, after) {
			return
		}
		fmt.Fprintf(w, "No flag or group of kiln %s matches %q.\n\n", c.Name, strings.Join(after, " "))
	} else if operation != "" && !full && takesOperation(fs, operation) {
		WriteHelp(w, c, fs, full, []string{operation})
		return
	}
	WriteHelp(w, c, fs, full, nil)
}
