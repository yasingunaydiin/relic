package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// JSON that keeps the order of keys and the exact spelling of numbers, so files we save differ only where a game changed.
type JSON struct {
	kind byte // '{', '[', '"' or 'r' for numbers, true, false and null
	keys []string
	vals []*JSON
	s    string
}

func str(s string) *JSON { return &JSON{kind: '"', s: s} }
func raw(s string) *JSON { return &JSON{kind: 'r', s: s} }

func (j *JSON) get(k string) *JSON {
	if j != nil && j.kind == '{' {
		for i, x := range j.keys {
			if x == k {
				return j.vals[i]
			}
		}
	}
	return nil
}

// with gives a copy with one key set, or removed when v is nil. The original never changes.
func (j *JSON) with(k string, v *JSON) *JSON {
	n := &JSON{kind: '{'}
	done := false
	if j != nil {
		for i, x := range j.keys {
			if x == k {
				done = true
				if v == nil {
					continue
				}
				n.keys, n.vals = append(n.keys, x), append(n.vals, v)
			} else {
				n.keys, n.vals = append(n.keys, x), append(n.vals, j.vals[i])
			}
		}
	}
	if !done && v != nil {
		n.keys, n.vals = append(n.keys, k), append(n.vals, v)
	}
	return n
}

func (j *JSON) str() string {
	if j != nil && j.kind == '"' {
		return j.s
	}
	return ""
}
func (j *JSON) num(or int) int {
	if j != nil && j.kind == 'r' {
		if n, err := strconv.Atoi(j.s); err == nil {
			return n
		}
	}
	return or
}

func (j *JSON) text() string {
	var b strings.Builder
	j.write(&b)
	return b.String()
}
func (j *JSON) write(b *strings.Builder) {
	switch j.kind {
	case 'r':
		b.WriteString(j.s)
	case '"':
		quote(j.s, b)
	case '[':
		b.WriteByte('[')
		for i, v := range j.vals {
			if i > 0 {
				b.WriteByte(',')
			}
			v.write(b)
		}
		b.WriteByte(']')
	default:
		b.WriteByte('{')
		for i, v := range j.vals {
			if i > 0 {
				b.WriteByte(',')
			}
			quote(j.keys[i], b)
			b.WriteByte(':')
			v.write(b)
		}
		b.WriteByte('}')
	}
}
func quote(s string, b *strings.Builder) {
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 32:
			fmt.Fprintf(b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
}

type parser struct {
	b []byte
	i int
}

func parseJSON(d []byte) (*JSON, error) {
	p := &parser{b: bytes.TrimPrefix(d, []byte("\xEF\xBB\xBF"))}
	if !utf8.Valid(p.b) {
		return nil, errors.New("The game list is damaged.")
	}
	v, err := p.value(0)
	if err != nil {
		return nil, err
	}
	p.space()
	if p.i != len(p.b) {
		return nil, errors.New("The game list has unexpected text at the end.")
	}
	return v, nil
}
func (p *parser) fail() error { return fmt.Errorf("The game list is damaged (position %d).", p.i) }
func (p *parser) space() {
	for p.i < len(p.b) && strings.IndexByte(" \t\n\r", p.b[p.i]) >= 0 {
		p.i++
	}
}
func (p *parser) peek() byte {
	if p.i < len(p.b) {
		return p.b[p.i]
	}
	return 0
}
func (p *parser) value(depth int) (*JSON, error) {
	if depth > 200 {
		return nil, p.fail()
	}
	p.space()
	switch c := p.peek(); c {
	case '{', '[':
		j, end := &JSON{kind: c}, c+2
		p.i++
		p.space()
		if p.peek() == end {
			p.i++
			return j, nil
		}
		for {
			p.space()
			if c == '{' {
				k, err := p.str()
				if err != nil {
					return nil, err
				}
				p.space()
				if p.peek() != ':' {
					return nil, p.fail()
				}
				p.i++
				j.keys = append(j.keys, k)
			}
			v, err := p.value(depth + 1)
			if err != nil {
				return nil, err
			}
			j.vals = append(j.vals, v)
			p.space()
			if p.peek() == ',' {
				p.i++
				continue
			}
			if p.peek() != end {
				return nil, p.fail()
			}
			p.i++
			return j, nil
		}
	case '"':
		s, err := p.str()
		return str(s), err
	default:
		from := p.i
		for p.i < len(p.b) && strings.IndexByte(" \t\n\r,]}", p.b[p.i]) < 0 {
			p.i++
		}
		r := string(p.b[from:p.i])
		if !json.Valid([]byte(r)) {
			return nil, p.fail()
		}
		return raw(r), nil
	}
}
func (p *parser) str() (string, error) {
	if p.peek() != '"' {
		return "", p.fail()
	}
	from, escaped := p.i, false
	for p.i++; p.i < len(p.b) && p.b[p.i] != '"'; p.i++ {
		if p.b[p.i] == '\\' {
			escaped = true
			p.i++
		}
	}
	if p.i >= len(p.b) {
		return "", p.fail()
	}
	p.i++
	part := p.b[from:p.i]
	if !escaped {
		return string(part[1 : len(part)-1]), nil
	}
	var s string
	if json.Unmarshal(part, &s) != nil || strings.Count(s, "\uFFFD") != bytes.Count(part, []byte("\uFFFD")) {
		return "", p.fail()
	}
	return s, nil
}
