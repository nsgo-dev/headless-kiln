package cardface

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo-game/pkg/cards/deck"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

// template is a parsed text with {field} and {field|filter} references.
type template []segment

// segment is literal text, or a field reference when field is set.
type segment struct {
	text, field, filter string
}

// parseTemplate parses s, refusing unclosed braces, unknown fields and unknown filters; {{ and }} write a brace.
func (l *Layout) parseTemplate(path, s string) (template, error) {
	var t template
	var lit strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '{' && i+1 < len(s) && s[i+1] == '{', c == '}' && i+1 < len(s) && s[i+1] == '}':
			lit.WriteByte(c)
			i++
		case c == '{':
			end := strings.IndexByte(s[i:], '}')
			if end < 0 {
				return nil, loaderr.Errorf(path, "close every { with }, or write {{ for a brace", "cardface: unclosed { in %q", s)
			}
			ref := s[i+1 : i+end]
			name, filter, _ := strings.Cut(ref, "|")
			name, filter = strings.TrimSpace(name), strings.TrimSpace(filter)
			if !l.knownField(name) {
				return nil, loaderr.Errorf(path, "name a card field: "+strings.Join(builtinFields, ", ")+", effects.<op>.<arg> or a field the cards overrides set", "cardface: unknown field {%s}", ref)
			}
			if filter != "" && !slices.Contains(filters, filter) {
				return nil, loaderr.Errorf(path, "use the filter upper, lower or title", "cardface: unknown filter %q in {%s}", filter, ref)
			}
			if lit.Len() > 0 {
				t = append(t, segment{text: lit.String()})
				lit.Reset()
			}
			t = append(t, segment{field: name, filter: filter})
			i += end
		case c == '}':
			return nil, loaderr.Errorf(path, "write }} for a closing brace", "cardface: stray } in %q", s)
		default:
			lit.WriteByte(c)
		}
	}
	if lit.Len() > 0 {
		t = append(t, segment{text: lit.String()})
	}
	return t, nil
}

// expand writes t with the card's fields.
func (t template) expand(fields map[string]string) string {
	var b strings.Builder
	for _, s := range t {
		if s.field == "" {
			b.WriteString(s.text)
			continue
		}
		v := fields[s.field]
		switch s.filter {
		case FilterUpper:
			v = strings.ToUpper(v)
		case FilterLower:
			v = strings.ToLower(v)
		case FilterTitle:
			v = titleCase(v)
		}
		b.WriteString(v)
	}
	return b.String()
}

// cardFields returns every field of def a template may name, with the display name and the layout's overrides for the card applied. The card set's text, after tr translates it when it is a string table key, gives the rules in place of RulesText, its flavour the flavor field, and its attributes the attrs.<name> fields.
func cardFields(def *deck.Definition, name string, tr func(string) string, over map[string]string) (map[string]string, error) {
	rules := RulesText(def)
	if def.Text != "" {
		s, err := def.FormatText(tr(def.Text))
		if err != nil {
			return nil, fmt.Errorf("cardface: card %s: text: %w", def.ID, err)
		}
		rules = s
	}
	f := map[string]string{
		FieldID:       def.ID,
		FieldName:     name,
		FieldCost:     strconv.Itoa(def.Cost),
		FieldType:     def.Type,
		FieldRarity:   def.Rarity,
		FieldTarget:   def.Target,
		FieldKeywords: strings.Join(def.Keywords, ", "),
		FieldUpgrade:  def.Upgrade,
		FieldRules:    rules,
	}
	if def.Flavor != "" {
		f[FieldFlavor] = tr(def.Flavor)
	}
	for k, v := range def.Attrs {
		f[AttrsPrefix+"."+k] = v
	}
	for _, e := range def.Effects {
		for _, k := range sortedKeys(e.Args) {
			key := "effects." + e.Op + "." + k
			if _, ok := f[key]; !ok {
				f[key] = argString(e.Args[k])
			}
		}
	}
	for k, v := range over {
		f[k] = v
	}
	return f, nil
}

// RulesText writes a card's rules from its effects in order, one sentence each, then its keywords: "Deal 6 damage." "Draw 2 cards.\nExhaust."
func RulesText(def *deck.Definition) string {
	var sentences []string
	for _, e := range def.Effects {
		sentences = append(sentences, effectText(e, def.Target))
	}
	text := strings.Join(sentences, " ")
	if len(def.Keywords) > 0 {
		kw := make([]string, len(def.Keywords))
		for i, k := range def.Keywords {
			kw[i] = titleCase(k) + "."
		}
		if text != "" {
			text += "\n"
		}
		text += strings.Join(kw, " ")
	}
	return text
}

// effectText is one effect as a sentence; an effect missing the arguments its wording needs is written as its operation and arguments.
func effectText(e deck.Effect, target string) string {
	arg := func(keys ...string) (string, bool) {
		for _, k := range keys {
			if v, ok := e.Args[k]; ok {
				return argString(v), true
			}
		}
		return "", false
	}
	switch e.Op {
	case "damage":
		if n, ok := arg("amount"); ok {
			s := "Deal " + n + " damage"
			switch target {
			case "all_enemies":
				s += " to ALL enemies"
			case "random":
				s += " to a random enemy"
			case "self":
				s += " to yourself"
			}
			if times, ok := arg("times"); ok && times != "1" {
				s += " " + times + " times"
			}
			return s + "."
		}
	case "block":
		if n, ok := arg("amount"); ok {
			return "Gain " + n + " Block."
		}
	case "draw":
		if n, ok := arg("count", "amount"); ok {
			if n == "1" {
				return "Draw 1 card."
			}
			return "Draw " + n + " cards."
		}
	case "apply":
		if status, ok := arg("status"); ok {
			n, ok := arg("stacks", "amount")
			if !ok {
				n = "1"
			}
			verb := "Apply"
			if target == "self" {
				verb = "Gain"
			}
			return verb + " " + n + " " + titleCase(status) + "."
		}
	}
	parts := []string{titleCase(e.Op)}
	for _, k := range sortedKeys(e.Args) {
		parts = append(parts, k+" "+argString(e.Args[k]))
	}
	return strings.Join(parts, " ") + "."
}

// argString writes an effect argument as the card shows it.
func argString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case uint64:
		return strconv.FormatUint(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	}
	return fmt.Sprint(v)
}

// titleCase turns snake_case and lower-case words into Title Case: one_enemy is One Enemy.
func titleCase(s string) string {
	words := strings.Fields(strings.ReplaceAll(s, "_", " "))
	for i, w := range words {
		r, n := utf8.DecodeRuneInString(w)
		words[i] = string(unicode.ToUpper(r)) + w[n:]
	}
	return strings.Join(words, " ")
}
