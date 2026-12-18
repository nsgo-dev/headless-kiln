// Package quakemap reads and writes Quake .map files, the text format TrenchBroom, J.A.C.K. and the Quake, Half-Life and Quake 2 compilers share: entities of key/value pairs holding convex brushes, each face a plane through three points with a texture and its projection, in the classic Quake form or Valve 220's explicit texture axes. It intersects each brush's half-spaces into convex polygons, projects texture coordinates as TrenchBroom does, fits brushes back to convex triangle meshes, and imports only the standard library.
package quakemap

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Map is a parsed .map file: its entities in file order, the first normally worldspawn.
type Map struct {
	Entities []Entity
	// Skipped lists the blocks Parse read past without understanding: Quake 3 patches (patchDef2, patchDef3) and brush primitives (brushDef, brushDef3).
	Skipped []Skip
}

// Skip is one block Parse left out.
type Skip struct {
	Line int
	Kind string
}

// Entity is one entity: its key/value pairs in file order and the brushes it holds.
type Entity struct {
	Line    int
	Props   []KeyValue
	Brushes []Brush
}

// KeyValue is one entity property.
type KeyValue struct{ Key, Value string }

// Get returns the value of the first property named key.
func (e *Entity) Get(key string) (string, bool) {
	for _, kv := range e.Props {
		if kv.Key == key {
			return kv.Value, true
		}
	}
	return "", false
}

// Set replaces the value of the first property named key, or appends it.
func (e *Entity) Set(key, value string) {
	for i := range e.Props {
		if e.Props[i].Key == key {
			e.Props[i].Value = value
			return
		}
	}
	e.Props = append(e.Props, KeyValue{key, value})
}

// Classname returns the entity's classname, "" when it has none.
func (e *Entity) Classname() string {
	c, _ := e.Get("classname")
	return c
}

// Brush is one convex brush: the intersection of the half-spaces behind its faces' planes.
type Brush struct {
	Line  int
	Faces []Face
}

// Face is one brush face: the plane through Points, whose normal (P2-P0)×(P1-P0) points out of the brush, and its texture projection.
type Face struct {
	Line    int
	Points  [3]Vec3
	Texture string
	// Valve reports Valve 220's form: UAxis and VAxis are the texture axes, and Offset shifts along them. In the classic form the axes follow from the plane (the paraxial projection) turned by Rotation.
	Valve        bool
	UAxis, VAxis Vec3
	Offset       [2]float64
	Rotation     float64
	Scale        [2]float64
	// Extra holds the numbers after the scale on the face's line, such as Quake 2's contents, flags and value, written back unchanged.
	Extra []string
}

// Format names the face forms a map uses: "valve220", "standard", "mixed", or "" for a map without faces.
func (m *Map) Format() string {
	var valve, std bool
	for _, e := range m.Entities {
		for _, b := range e.Brushes {
			for _, f := range b.Faces {
				if f.Valve {
					valve = true
				} else {
					std = true
				}
			}
		}
	}
	switch {
	case valve && std:
		return "mixed"
	case valve:
		return "valve220"
	case std:
		return "standard"
	}
	return ""
}

// SyntaxError is a malformed .map, at a 1-based line.
type SyntaxError struct {
	Line int
	Msg  string
}

func (e *SyntaxError) Error() string { return fmt.Sprintf("line %d: %s", e.Line, e.Msg) }

type token struct {
	text   string
	line   int
	quoted bool
}

type lexer struct {
	src  string
	pos  int
	line int
	peek *token
}

// next returns the next token, nil at the end of the input. A token is a quoted string (where \" is a quote), one of ( ) [ ] { }, or a run of other non-space characters; // starts a comment to the end of the line.
func (l *lexer) next() (*token, error) {
	if l.peek != nil {
		t := l.peek
		l.peek = nil
		return t, nil
	}
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		switch {
		case c == '\n':
			l.line++
			l.pos++
		case c == ' ' || c == '\t' || c == '\r' || c == '\f' || c == '\v':
			l.pos++
		case c == '/' && l.pos+1 < len(l.src) && l.src[l.pos+1] == '/':
			for l.pos < len(l.src) && l.src[l.pos] != '\n' {
				l.pos++
			}
		case c == '"':
			start := l.line
			l.pos++
			var b strings.Builder
			for {
				if l.pos >= len(l.src) {
					return nil, &SyntaxError{start, "unterminated quoted string"}
				}
				c := l.src[l.pos]
				if c == '\\' && l.pos+1 < len(l.src) && l.src[l.pos+1] == '"' {
					b.WriteByte('"')
					l.pos += 2
					continue
				}
				if c == '"' {
					l.pos++
					break
				}
				if c == '\n' {
					return nil, &SyntaxError{start, "unterminated quoted string"}
				}
				b.WriteByte(c)
				l.pos++
			}
			return &token{text: b.String(), line: start, quoted: true}, nil
		case strings.IndexByte("()[]{}", c) >= 0:
			l.pos++
			return &token{text: string(c), line: l.line}, nil
		default:
			start := l.pos
			for l.pos < len(l.src) {
				c := l.src[l.pos]
				if c <= ' ' || strings.IndexByte("()[]{}\"", c) >= 0 {
					break
				}
				l.pos++
			}
			return &token{text: l.src[start:l.pos], line: l.line}, nil
		}
	}
	return nil, nil
}

func (l *lexer) unread(t *token) { l.peek = t }

// expect reads one token that must be text.
func (l *lexer) expect(text, what string) (*token, error) {
	t, err := l.next()
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, &SyntaxError{l.line, fmt.Sprintf("unexpected end of file, want %q %s", text, what)}
	}
	if t.text != text || t.quoted {
		return nil, &SyntaxError{t.line, fmt.Sprintf("want %q %s, got %q", text, what, t.text)}
	}
	return t, nil
}

func (l *lexer) number(what string) (float64, *token, error) {
	t, err := l.next()
	if err != nil {
		return 0, nil, err
	}
	if t == nil {
		return 0, nil, &SyntaxError{l.line, "unexpected end of file, want " + what}
	}
	v, perr := strconv.ParseFloat(t.text, 64)
	if perr != nil || t.quoted {
		return 0, nil, &SyntaxError{t.line, fmt.Sprintf("want %s, got %q", what, t.text)}
	}
	return v, t, nil
}

// Parse reads a .map file. Errors are *SyntaxError values that name the line.
func Parse(data []byte) (*Map, error) {
	l := &lexer{src: string(data), line: 1}
	if strings.HasPrefix(l.src, "\uFEFF") {
		l.pos = 3
	}
	m := &Map{}
	for {
		t, err := l.next()
		if err != nil {
			return nil, err
		}
		if t == nil {
			return m, nil
		}
		if t.text != "{" || t.quoted {
			return nil, &SyntaxError{t.line, fmt.Sprintf("want \"{\" opening an entity, got %q", t.text)}
		}
		e, err := l.entity(t.line, m)
		if err != nil {
			return nil, err
		}
		m.Entities = append(m.Entities, e)
	}
}

func (l *lexer) entity(line int, m *Map) (Entity, error) {
	e := Entity{Line: line}
	for {
		t, err := l.next()
		if err != nil {
			return e, err
		}
		if t == nil {
			return e, &SyntaxError{line, "entity is not closed with \"}\""}
		}
		switch {
		case t.quoted:
			v, err := l.next()
			if err != nil {
				return e, err
			}
			if v == nil || !v.quoted {
				return e, &SyntaxError{t.line, fmt.Sprintf("property %q has no quoted value", t.text)}
			}
			e.Props = append(e.Props, KeyValue{t.text, v.text})
		case t.text == "}":
			return e, nil
		case t.text == "{":
			// A brush, or a Quake 3 patch or brush primitive, whose keyword follows the brace.
			k, err := l.next()
			if err != nil {
				return e, err
			}
			if k != nil && !k.quoted && (k.text == "patchDef2" || k.text == "patchDef3" || k.text == "brushDef" || k.text == "brushDef3") {
				if err := l.skipBlock(t.line); err != nil {
					return e, err
				}
				m.Skipped = append(m.Skipped, Skip{Line: k.line, Kind: k.text})
				continue
			}
			if k != nil {
				l.unread(k)
			}
			b, err := l.brush(t.line)
			if err != nil {
				return e, err
			}
			e.Brushes = append(e.Brushes, b)
		default:
			return e, &SyntaxError{t.line, fmt.Sprintf("want a quoted property, \"{\" opening a brush or \"}\", got %q", t.text)}
		}
	}
}

// skipBlock reads past the rest of a block whose opening brace is already read.
func (l *lexer) skipBlock(line int) error {
	depth := 1
	for depth > 0 {
		t, err := l.next()
		if err != nil {
			return err
		}
		if t == nil {
			return &SyntaxError{line, "block is not closed with \"}\""}
		}
		if !t.quoted {
			switch t.text {
			case "{":
				depth++
			case "}":
				depth--
			}
		}
	}
	return nil
}

func (l *lexer) brush(line int) (Brush, error) {
	b := Brush{Line: line}
	for {
		t, err := l.next()
		if err != nil {
			return b, err
		}
		if t == nil {
			return b, &SyntaxError{line, "brush is not closed with \"}\""}
		}
		if t.text == "}" && !t.quoted {
			return b, nil
		}
		if t.text != "(" || t.quoted {
			return b, &SyntaxError{t.line, fmt.Sprintf("want \"(\" opening a face's first point or \"}\" closing the brush, got %q", t.text)}
		}
		l.unread(t)
		f, err := l.face()
		if err != nil {
			return b, err
		}
		b.Faces = append(b.Faces, f)
	}
}

func (l *lexer) face() (Face, error) {
	var f Face
	for i := range 3 {
		t, err := l.expect("(", fmt.Sprintf("opening point %d of a face", i+1))
		if err != nil {
			return f, err
		}
		if i == 0 {
			f.Line = t.line
		}
		for j := range 3 {
			v, _, err := l.number("a point coordinate")
			if err != nil {
				return f, err
			}
			f.Points[i][j] = v
		}
		if _, err := l.expect(")", "closing a point"); err != nil {
			return f, err
		}
	}
	t, err := l.next()
	if err != nil {
		return f, err
	}
	if t == nil || (!t.quoted && strings.IndexByte("()[]{}", t.text[0]) >= 0) {
		return f, &SyntaxError{f.Line, "face has no texture name"}
	}
	f.Texture = t.text
	t, err = l.next()
	if err != nil {
		return f, err
	}
	if t != nil && t.text == "[" && !t.quoted {
		f.Valve = true
		for k, axis := range []*Vec3{&f.UAxis, &f.VAxis} {
			if k == 1 {
				if _, err := l.expect("[", "opening the V texture axis"); err != nil {
					return f, err
				}
			}
			for j := range 3 {
				v, _, err := l.number("a texture axis component")
				if err != nil {
					return f, err
				}
				axis[j] = v
			}
			if f.Offset[k], _, err = l.number("a texture offset"); err != nil {
				return f, err
			}
			if _, err := l.expect("]", "closing a texture axis"); err != nil {
				return f, err
			}
		}
	} else {
		l.unread(t)
		for k := range 2 {
			if f.Offset[k], _, err = l.number("a texture offset"); err != nil {
				return f, err
			}
		}
	}
	if f.Rotation, _, err = l.number("a texture rotation"); err != nil {
		return f, err
	}
	last := f.Line
	for k := range 2 {
		var st *token
		if f.Scale[k], st, err = l.number("a texture scale"); err != nil {
			return f, err
		}
		last = st.line
	}
	// Quake 2 and later add content and surface flags and a value on the face's line.
	for {
		t, err := l.next()
		if err != nil {
			return f, err
		}
		if t == nil {
			break
		}
		if t.quoted || t.line != last {
			l.unread(t)
			break
		}
		if _, perr := strconv.ParseFloat(t.text, 64); perr != nil {
			l.unread(t)
			break
		}
		f.Extra = append(f.Extra, t.text)
	}
	if _, err := f.Plane(); err != nil {
		return f, &SyntaxError{f.Line, err.Error()}
	}
	return f, nil
}

// ErrDegenerateFace reports a face whose three points span no plane.
var ErrDegenerateFace = errors.New("face points are collinear and span no plane")
