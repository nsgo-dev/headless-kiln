package collada

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// elem is an XML element by local names: Collada 1.4 and 1.5 share their element names, and the reader ignores namespaces.
type elem struct {
	name  string
	attrs map[string]string
	kids  []*elem
	text  string
}

// maxDepth bounds how deeply the document's elements may nest.
const maxDepth = 512

func parseXML(data []byte) (*elem, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = false
	var stack []*elem
	var root *elem
	var text strings.Builder
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("collada: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if len(stack) >= maxDepth {
				return nil, fmt.Errorf("collada: elements nest more than %d deep", maxDepth)
			}
			e := &elem{name: t.Name.Local, attrs: map[string]string{}}
			for _, a := range t.Attr {
				e.attrs[a.Name.Local] = a.Value
			}
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.kids = append(p.kids, e)
			} else if root == nil {
				root = e
			}
			stack = append(stack, e)
			text.Reset()
		case xml.CharData:
			if len(stack) > 0 {
				text.Write(t)
			}
		case xml.EndElement:
			if len(stack) == 0 {
				return nil, errors.New("collada: unbalanced end element")
			}
			e := stack[len(stack)-1]
			if len(e.kids) == 0 {
				e.text = strings.TrimSpace(text.String())
			}
			text.Reset()
			stack = stack[:len(stack)-1]
		}
	}
	if root == nil {
		return nil, errors.New("collada: the file holds no XML element")
	}
	if len(stack) > 0 {
		return nil, errors.New("collada: the document ends inside an element")
	}
	return root, nil
}

func (e *elem) child(name string) *elem {
	if e == nil {
		return nil
	}
	for _, k := range e.kids {
		if k.name == name {
			return k
		}
	}
	return nil
}

func (e *elem) all(name string) []*elem {
	if e == nil {
		return nil
	}
	var out []*elem
	for _, k := range e.kids {
		if k.name == name {
			out = append(out, k)
		}
	}
	return out
}

// path follows child names down from e.
func (e *elem) path(names ...string) *elem {
	for _, n := range names {
		e = e.child(n)
	}
	return e
}

func (e *elem) attr(name string) string {
	if e == nil {
		return ""
	}
	return e.attrs[name]
}

func (e *elem) intAttr(name string, def int) int {
	if s := e.attr(name); s != "" {
		if v, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
			return v
		}
	}
	return def
}

// floats parses e's text as whitespace-separated numbers, nil when any is not one.
func (e *elem) floats() []float64 {
	if e == nil {
		return nil
	}
	fs := strings.Fields(e.text)
	out := make([]float64, len(fs))
	for i, f := range fs {
		v, err := strconv.ParseFloat(f, 64)
		if err != nil {
			switch strings.ToLower(f) {
			case "inf", "+inf":
				v = math.Inf(1)
			case "-inf":
				v = math.Inf(-1)
			default:
				return nil
			}
		}
		out[i] = v
	}
	return out
}

// ints parses e's text as whitespace-separated integers, ok false when any is not one.
func (e *elem) ints() ([]int, bool) {
	if e == nil {
		return nil, true
	}
	fs := strings.Fields(e.text)
	out := make([]int, len(fs))
	for i, f := range fs {
		v, err := strconv.Atoi(f)
		if err != nil {
			return nil, false
		}
		out[i] = v
	}
	return out, true
}

// float returns e's text as one number, def when it is not one.
func (e *elem) float(def float64) float64 {
	v := e.floats()
	if len(v) == 0 || math.IsNaN(v[0]) || math.IsInf(v[0], 0) {
		return def
	}
	return v[0]
}

func urlID(u string) string { return strings.TrimPrefix(strings.TrimSpace(u), "#") }

// str returns e's text, "" for a missing element.
func (e *elem) str() string {
	if e == nil {
		return ""
	}
	return e.text
}
