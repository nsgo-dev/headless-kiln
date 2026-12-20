// Package localize bakes localized variants of text-bearing assets: it reads string tables, lays text out in named boxes with per-script font fallback, auto-shrink, word wrap and basic right-to-left support, and rasterizes it deterministically; it also lists the baked files, and per-locale folders of other assets, in NSGo Game localized asset manifests.
package localize

import (
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
)

// Table holds one string per key and locale.
type Table struct {
	Locales []string                     // in the order first seen
	Keys    []string                     // in the order first seen
	Strings map[string]map[string]string // locale -> key -> text
}

// NewTable returns an empty table.
func NewTable() *Table { return &Table{Strings: map[string]map[string]string{}} }

// Set records text for key in locale; a later value replaces an earlier one.
func (t *Table) Set(locale, key, text string) {
	if !slices.Contains(t.Locales, locale) {
		t.Locales = append(t.Locales, locale)
		t.Strings[locale] = map[string]string{}
	}
	if !slices.Contains(t.Keys, key) {
		t.Keys = append(t.Keys, key)
	}
	t.Strings[locale][key] = text
}

// Lookup returns the text of key in locale.
func (t *Table) Lookup(locale, key string) (string, bool) {
	s, ok := t.Strings[locale][key]
	return s, ok
}

// Merge adds every locale, key and string of o, replacing the strings t already has.
func (t *Table) Merge(o *Table) {
	for _, k := range o.Keys {
		if !slices.Contains(t.Keys, k) {
			t.Keys = append(t.Keys, k)
		}
	}
	for _, loc := range o.Locales {
		if !slices.Contains(t.Locales, loc) {
			t.Locales = append(t.Locales, loc)
			t.Strings[loc] = map[string]string{}
		}
		for _, k := range o.Keys {
			if s, ok := o.Strings[loc][k]; ok {
				t.Set(loc, k, s)
			}
		}
	}
}

// ParseTable reads a string table, choosing the format by the file name's extension: .csv (a key column then one column per locale, named in the header row), .po (gettext, one locale per file) or .xlf/.xliff (XLIFF 1.2 or 2.0, the source and target languages).
func ParseTable(name string, data []byte) (*Table, error) {
	data = bytes.TrimPrefix(data, []byte("\uFEFF"))
	var (
		t   *Table
		err error
	)
	switch strings.ToLower(filepath.Ext(name)) {
	case ".csv":
		t, err = parseCSV(data)
	case ".po":
		t, err = parsePO(name, data)
	case ".xlf", ".xliff":
		t, err = parseXLIFF(data)
	default:
		return nil, fmt.Errorf("%s: unknown string table format; want .csv, .po, .xlf or .xliff", name)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if len(t.Keys) == 0 {
		return nil, fmt.Errorf("%s: no strings", name)
	}
	return t, nil
}

func parseCSV(data []byte) (*Table, error) {
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 || len(rows[0]) < 2 {
		return nil, errors.New("want a header row: key, then one column per locale")
	}
	header := rows[0]
	for i, h := range header {
		header[i] = strings.TrimSpace(h)
		if header[i] == "" {
			return nil, fmt.Errorf("header column %d is empty", i+1)
		}
	}
	for i, h := range header[1:] {
		if slices.Contains(header[1:i+1], h) {
			return nil, fmt.Errorf("locale %q appears twice in the header", h)
		}
	}
	t := NewTable()
	t.Locales = slices.Clone(header[1:])
	for _, loc := range t.Locales {
		t.Strings[loc] = map[string]string{}
	}
	seen := map[string]int{}
	for i, row := range rows[1:] {
		line := i + 2
		if len(row) == 0 || (len(row) == 1 && strings.TrimSpace(row[0]) == "") {
			continue
		}
		key := strings.TrimSpace(row[0])
		if key == "" {
			return nil, fmt.Errorf("row %d has no key", line)
		}
		if prev, ok := seen[key]; ok {
			return nil, fmt.Errorf("row %d repeats key %q from row %d", line, key, prev)
		}
		seen[key] = line
		if len(row) > len(header) {
			return nil, fmt.Errorf("row %d has %d columns, the header %d", line, len(row), len(header))
		}
		t.Keys = append(t.Keys, key)
		for c := 1; c < len(row); c++ {
			// An empty cell is an untranslated string, reported as missing rather than drawn as nothing.
			if row[c] != "" {
				t.Strings[header[c]][key] = row[c]
			}
		}
	}
	return t, nil
}

// parsePO reads a gettext catalogue. A message's key is its msgctxt when it has one, else its msgid; the locale is the header's Language, else the file name without its extension. Fuzzy and untranslated messages are skipped, as gettext skips them, but their keys are kept so they report as missing.
func parsePO(name string, data []byte) (*Table, error) {
	type entry struct {
		ctxt, id, str *string
		fuzzy         bool
		line          int
	}
	var (
		entries []entry
		cur     entry
		target  *string // the string continuation lines append to
		fuzzy   bool    // flags read since the last message
	)
	flush := func() {
		if cur.id != nil || cur.ctxt != nil || cur.str != nil {
			entries = append(entries, cur)
		}
		cur, target = entry{}, nil
	}
	for n, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		lineNo := n + 1
		switch {
		case line == "":
			continue
		case strings.HasPrefix(line, "#"):
			if cur.str != nil {
				flush()
			}
			if strings.HasPrefix(line, "#,") {
				for _, f := range strings.Split(line[2:], ",") {
					fuzzy = fuzzy || strings.TrimSpace(f) == "fuzzy"
				}
			}
			continue
		case strings.HasPrefix(line, `"`):
			if target == nil {
				return nil, fmt.Errorf("line %d: string continues no keyword", lineNo)
			}
			s, err := poString(line)
			if err != nil {
				return nil, fmt.Errorf("line %d: %w", lineNo, err)
			}
			*target += s
			continue
		}
		kw, rest, _ := strings.Cut(line, " ")
		s, err := poString(strings.TrimSpace(rest))
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", lineNo, err)
		}
		v := &s
		switch {
		case kw == "msgctxt", kw == "msgid":
			if cur.str != nil || cur.id != nil {
				flush()
			}
			if cur.ctxt == nil {
				cur.line, cur.fuzzy, fuzzy = lineNo, fuzzy, false
			}
			if kw == "msgctxt" {
				cur.ctxt = v
			} else {
				cur.id = v
			}
		case kw == "msgid_plural", strings.HasPrefix(kw, "msgstr[") && kw != "msgstr[0]":
			v = new(string) // plural source text and plural forms past the first are not used
		case kw == "msgstr", kw == "msgstr[0]":
			cur.str = v
		default:
			return nil, fmt.Errorf("line %d: unknown keyword %q", lineNo, kw)
		}
		target = v
	}
	flush()

	locale := ""
	t := NewTable()
	t.Keys = nil
	var msgs []entry
	for _, e := range entries {
		if e.id == nil {
			return nil, fmt.Errorf("line %d: message has no msgid", e.line)
		}
		if *e.id == "" && e.ctxt == nil {
			if e.str != nil {
				for _, h := range strings.Split(*e.str, "\n") {
					if k, v, ok := strings.Cut(h, ":"); ok && strings.EqualFold(strings.TrimSpace(k), "Language") {
						locale = strings.TrimSpace(v)
					}
				}
			}
			continue
		}
		msgs = append(msgs, e)
	}
	if locale == "" {
		locale = strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	}
	t.Locales = []string{locale}
	t.Strings[locale] = map[string]string{}
	for _, e := range msgs {
		key := *e.id
		if e.ctxt != nil {
			key = *e.ctxt
		}
		if slices.Contains(t.Keys, key) {
			return nil, fmt.Errorf("line %d: key %q repeats", e.line, key)
		}
		t.Keys = append(t.Keys, key)
		if !e.fuzzy && e.str != nil && *e.str != "" {
			t.Strings[locale][key] = *e.str
		}
	}
	return t, nil
}

// poString unquotes one C-style quoted PO string.
func poString(s string) (string, error) {
	if len(s) < 2 || s[0] != '"' || s[len(s)-1] != '"' {
		return "", fmt.Errorf("want a quoted string, got %q", s)
	}
	var b strings.Builder
	in := s[1 : len(s)-1]
	for i := 0; i < len(in); i++ {
		c := in[i]
		if c != '\\' {
			b.WriteByte(c)
			continue
		}
		i++
		if i == len(in) {
			return "", fmt.Errorf("string %s ends in a backslash", s)
		}
		switch in[i] {
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'r':
			b.WriteByte('\r')
		case '"', '\\':
			b.WriteByte(in[i])
		default:
			return "", fmt.Errorf("unknown escape \\%c in %s", in[i], s)
		}
	}
	return b.String(), nil
}

// parseXLIFF reads XLIFF 1.2 (file source-language/target-language, trans-unit keyed by resname or id) and 2.0 (xliff srcLang/trgLang, unit keyed by name or id, its segments joined). Text inside inline elements is kept; their markup is dropped.
func parseXLIFF(data []byte) (*Table, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	t := NewTable()
	t.Keys = nil
	var (
		version            string
		docSrc, docTrg     string
		fileSrc, fileTrg   string
		unitKey            string
		inUnit             bool
		depth              int // depth inside source or target
		into               *strings.Builder
		srcText, trgText   strings.Builder
		hasSource, hasTrgt bool
		altDepth           int // depth inside alt-trans, whose suggestions are not translations
	)
	attr := func(se xml.StartElement, name string) string {
		for _, a := range se.Attr {
			if a.Name.Local == name {
				return a.Value
			}
		}
		return ""
	}
	addLocale := func(loc string) {
		if loc != "" && !slices.Contains(t.Locales, loc) {
			t.Locales = append(t.Locales, loc)
			t.Strings[loc] = map[string]string{}
		}
	}
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch el := tok.(type) {
		case xml.StartElement:
			if into != nil {
				depth++
				continue
			}
			if altDepth > 0 || el.Name.Local == "alt-trans" {
				altDepth++
				continue
			}
			switch el.Name.Local {
			case "xliff":
				version = attr(el, "version")
				docSrc, docTrg = attr(el, "srcLang"), attr(el, "trgLang")
				if version != "1.2" && !strings.HasPrefix(version, "2.") {
					return nil, fmt.Errorf("unsupported XLIFF version %q; want 1.2 or 2.x", version)
				}
			case "file":
				fileSrc, fileTrg = docSrc, docTrg
				if version == "1.2" {
					fileSrc, fileTrg = attr(el, "source-language"), attr(el, "target-language")
				}
				if fileSrc == "" {
					return nil, errors.New("file has no source language")
				}
				addLocale(fileSrc)
				addLocale(fileTrg)
			case "trans-unit", "unit":
				unitKey = attr(el, "resname")
				if unitKey == "" {
					unitKey = attr(el, "name")
				}
				if unitKey == "" {
					unitKey = attr(el, "id")
				}
				if unitKey == "" {
					return nil, fmt.Errorf("%s has no id", el.Name.Local)
				}
				inUnit = true
				srcText.Reset()
				trgText.Reset()
				hasSource, hasTrgt = false, false
			case "source":
				if inUnit {
					into, depth, hasSource = &srcText, 0, true
				}
			case "target":
				if inUnit {
					into, depth, hasTrgt = &trgText, 0, true
				}
			}
		case xml.EndElement:
			if into != nil {
				if depth > 0 {
					depth--
					continue
				}
				into = nil
				continue
			}
			if altDepth > 0 {
				altDepth--
				continue
			}
			if el.Name.Local == "trans-unit" || el.Name.Local == "unit" {
				inUnit = false
				if !slices.Contains(t.Keys, unitKey) {
					t.Keys = append(t.Keys, unitKey)
				}
				if hasSource && srcText.Len() > 0 {
					t.Strings[fileSrc][unitKey] = srcText.String()
				}
				if hasTrgt && fileTrg != "" && trgText.Len() > 0 {
					t.Strings[fileTrg][unitKey] = trgText.String()
				}
			}
		case xml.CharData:
			if into != nil {
				into.Write(el)
			}
		}
	}
	if version == "" {
		return nil, errors.New("no <xliff> element")
	}
	return t, nil
}

// quoteRune names a rune for reports: U+4E2D.
func quoteRune(r rune) string { return fmt.Sprintf("U+%04X", r) }

// MarshalTable writes locale target of t as a string table in the format of name's extension, beside the source locale's text: a CSV with key, source and target columns; a gettext catalogue for target whose msgid is the source text (and msgctxt the key, where they differ); or XLIFF 2.0 with source and target segments. ParseTable reads it back to the same keys and strings.
func MarshalTable(name string, t *Table, source, target string) ([]byte, error) {
	var b bytes.Buffer
	switch strings.ToLower(filepath.Ext(name)) {
	case ".csv":
		w := csv.NewWriter(&b)
		w.Write([]string{"key", source, target})
		for _, k := range t.Keys {
			src, _ := t.Lookup(source, k)
			trg, _ := t.Lookup(target, k)
			w.Write([]string{k, src, trg})
		}
		w.Flush()
		if err := w.Error(); err != nil {
			return nil, err
		}
	case ".po":
		fmt.Fprintf(&b, "msgid \"\"\nmsgstr \"\"\n%s\n%s\n", poQuote("Language: "+target+"\n"), poQuote("Content-Type: text/plain; charset=UTF-8\n"))
		for _, k := range t.Keys {
			src, ok := t.Lookup(source, k)
			if !ok {
				src = k
			}
			b.WriteByte('\n')
			if src != k {
				fmt.Fprintf(&b, "msgctxt %s\n", poQuote(k))
			}
			trg, _ := t.Lookup(target, k)
			fmt.Fprintf(&b, "msgid %s\nmsgstr %s\n", poQuote(src), poQuote(trg))
		}
	case ".xlf", ".xliff":
		esc := func(s string) string {
			var e bytes.Buffer
			xml.EscapeText(&e, []byte(s))
			return e.String()
		}
		fmt.Fprintf(&b, "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<xliff xmlns=\"urn:oasis:names:tc:xliff:document:2.0\" version=\"2.0\" srcLang=\"%s\" trgLang=\"%s\">\n  <file id=\"f1\">\n", esc(source), esc(target))
		for i, k := range t.Keys {
			// The key goes in name, since a unit id must be an NMTOKEN and a key need not be one.
			fmt.Fprintf(&b, "    <unit id=\"u%d\" name=\"%s\">\n      <segment>\n        <source>", i+1, esc(k))
			src, _ := t.Lookup(source, k)
			b.WriteString(esc(src))
			b.WriteString("</source>\n")
			if trg, ok := t.Lookup(target, k); ok {
				fmt.Fprintf(&b, "        <target>%s</target>\n", esc(trg))
			}
			b.WriteString("      </segment>\n    </unit>\n")
		}
		b.WriteString("  </file>\n</xliff>\n")
	default:
		return nil, fmt.Errorf("%s: unknown string table format; want .csv, .po, .xlf or .xliff", name)
	}
	return b.Bytes(), nil
}

// MarshalCSV writes every locale of t as the CSV ParseTable reads: a key column, then one column per locale in t's order, with an empty cell for a string a locale lacks.
func MarshalCSV(t *Table) ([]byte, error) {
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	w.Write(append([]string{"key"}, t.Locales...))
	for _, k := range t.Keys {
		row := []string{k}
		for _, loc := range t.Locales {
			s, _ := t.Lookup(loc, k)
			row = append(row, s)
		}
		w.Write(row)
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// poQuote quotes s as one C-style PO string, with the escapes poString reads.
func poQuote(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\t", `\t`, "\r", `\r`)
	return `"` + r.Replace(s) + `"`
}
