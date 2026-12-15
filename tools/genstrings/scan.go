// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// found is one L("…") key, or one problem, at a line of a Swift file.
type found struct {
	Line int
	Text string // the decoded key, or the message
}

// scanResult is what scanSwift finds in one file.
type scanResult struct {
	Keys     []found
	Errors   []found // the file breaks the L("…") contract: a key cannot be read
	Warnings []found // an L( call whose key cannot be collected
}

// scanSwift finds the keys of all L("…") calls in Swift source code.
//
// It is a small tokenizer, not a regular expression, so that it skips
// comments (// and nested /* */), string literals (plain, multi-line and
// raw) and still looks inside string interpolations, where calls like
// "\(L("Boyut")): \(size)" are common. A call is the identifier L directly
// followed by "(", so URL(…), myL(…) and func L(…) do not count. The first
// argument may follow on the next line; it must be a single plain string
// literal without interpolation.
func scanSwift(src string) scanResult {
	s := &scanner{src: src}
	for i := 0; i < len(src); i++ {
		if src[i] == '\n' {
			s.lineStarts = append(s.lineStarts, i+1)
		}
	}
	s.code(false)
	return s.res
}

type scanner struct {
	src        string
	pos        int
	lineStarts []int // offsets where lines 2, 3, … start
	res        scanResult

	lastIdent    string // the identifier before the current token, for "func L("
	lastIdentEnd int
}

func (s *scanner) line(pos int) int {
	return sort.SearchInts(s.lineStarts, pos+1) + 1
}

func (s *scanner) at(i int) byte {
	if i < len(s.src) {
		return s.src[i]
	}
	return 0
}

func isIdentByte(c byte) bool {
	return c == '_' || c == '$' || c >= 0x80 ||
		('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z') || ('0' <= c && c <= '9')
}

// code scans Swift code until the end of the source or, inside a string
// interpolation, until the ")" that closes it.
func (s *scanner) code(interpolation bool) {
	depth := 0
	for s.pos < len(s.src) {
		c := s.src[s.pos]
		switch {
		case c == '/' && s.at(s.pos+1) == '/':
			s.skipLineComment()
		case c == '/' && s.at(s.pos+1) == '*':
			s.pos = s.blockCommentEnd(s.pos)
		case c == '"' || (c == '#' && s.rawStringAt(s.pos)):
			s.skipString()
		case c == '(':
			depth++
			s.pos++
		case c == ')':
			s.pos++
			if interpolation && depth == 0 {
				return
			}
			depth--
		case isIdentByte(c):
			start := s.pos
			for s.pos < len(s.src) && isIdentByte(s.src[s.pos]) {
				s.pos++
			}
			ident := s.src[start:s.pos]
			if ident == "L" && s.at(s.pos) == '(' && !s.isDefinition(start) {
				s.call(start, s.pos+1)
			}
			s.lastIdent, s.lastIdentEnd = ident, s.pos
		default:
			s.pos++
		}
	}
}

// isDefinition reports whether the L at start is the name in "func L(".
func (s *scanner) isDefinition(start int) bool {
	return s.lastIdent == "func" && strings.TrimSpace(s.src[s.lastIdentEnd:start]) == ""
}

func (s *scanner) skipLineComment() {
	for s.pos < len(s.src) && s.src[s.pos] != '\n' {
		s.pos++
	}
}

// blockCommentEnd returns the offset after the /* … */ comment starting
// at i; Swift block comments nest.
func (s *scanner) blockCommentEnd(i int) int {
	depth := 0
	for i < len(s.src) {
		switch {
		case s.src[i] == '/' && s.at(i+1) == '*':
			depth++
			i += 2
		case s.src[i] == '*' && s.at(i+1) == '/':
			depth--
			i += 2
			if depth == 0 {
				return i
			}
		default:
			i++
		}
	}
	return i
}

// rawStringAt reports whether the '#' at i starts a raw string literal
// (#"…"#, ##"…"##, #"""…"""#) rather than #if, #selector, ….
func (s *scanner) rawStringAt(i int) bool {
	j := i
	for j < len(s.src) && s.src[j] == '#' {
		j++
	}
	return j > i && s.at(j) == '"'
}

// skipString skips the string literal at s.pos, scanning the code inside
// its interpolations.
func (s *scanner) skipString() {
	hashes := 0
	for s.at(s.pos) == '#' {
		hashes++
		s.pos++
	}
	delim := strings.Repeat("#", hashes)
	multi := strings.HasPrefix(s.src[s.pos:], `"""`)
	if multi {
		s.pos += 3
	} else {
		s.pos++
	}
	for s.pos < len(s.src) {
		c := s.src[s.pos]
		switch {
		case c == '\\' && strings.HasPrefix(s.src[s.pos+1:], delim):
			s.pos += 1 + hashes
			if s.at(s.pos) == '(' {
				s.pos++
				s.code(true)
			} else {
				s.pos++ // the escaped character; \u{…} needs nothing more
			}
		case c == '"' && multi && strings.HasPrefix(s.src[s.pos:], `"""`+delim):
			s.pos += 3 + hashes
			return
		case c == '"' && !multi && strings.HasPrefix(s.src[s.pos+1:], delim):
			s.pos += 1 + hashes
			return
		case c == '\n' && !multi:
			return // unterminated; the compiler reports it
		default:
			s.pos++
		}
	}
}

// call looks at the first argument of the L( call whose name starts at
// start; args is the offset just after "(". It does not move s.pos: the
// main loop goes on scanning the arguments as ordinary code.
func (s *scanner) call(start, args int) {
	line := s.line(start)
	i := s.skipSpace(args)
	switch {
	case strings.HasPrefix(s.src[i:], `"""`) || (s.at(i) == '#' && s.rawStringAt(i)):
		s.res.Errors = append(s.res.Errors, found{line, "L( key must be a plain one-line string literal, not a multi-line or raw string"})
	case s.at(i) == '"':
		key, end, err := decodeLiteral(s.src, i)
		if err != nil {
			s.res.Errors = append(s.res.Errors, found{s.line(i), "L( key: " + err.Error()})
			return
		}
		if next := s.at(s.skipSpace(end)); next != ',' && next != ')' {
			s.res.Errors = append(s.res.Errors, found{line, "L( key must be a single string literal (no concatenation or method calls)"})
			return
		}
		s.res.Keys = append(s.res.Keys, found{line, key})
	default:
		s.res.Warnings = append(s.res.Warnings, found{line, "L( called without a string literal as its first argument; that key cannot be collected"})
	}
}

// skipSpace returns the offset of the next byte at or after i that is not
// white space or part of a comment.
func (s *scanner) skipSpace(i int) int {
	for i < len(s.src) {
		switch c := s.src[i]; {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '/' && s.at(i+1) == '/':
			for i < len(s.src) && s.src[i] != '\n' {
				i++
			}
		case c == '/' && s.at(i+1) == '*':
			i = s.blockCommentEnd(i)
		default:
			return i
		}
	}
	return i
}

// decodeLiteral decodes the plain Swift string literal starting with the
// '"' at src[start] and returns its value and the offset after the closing
// quote.
func decodeLiteral(src string, start int) (string, int, error) {
	var b strings.Builder
	i := start + 1
	for i < len(src) {
		c := src[i]
		switch c {
		case '"':
			return b.String(), i + 1, nil
		case '\n', '\r':
			return "", 0, fmt.Errorf("unterminated string literal")
		case '\\':
			if i+1 >= len(src) {
				return "", 0, fmt.Errorf("unterminated string literal")
			}
			e := src[i+1]
			i += 2
			switch e {
			case '\\', '"', '\'':
				b.WriteByte(e)
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case '0':
				b.WriteByte(0)
			case '(':
				return "", 0, fmt.Errorf("string interpolation is not allowed in a key; use a format such as L(\"%%@ dosya\", name)")
			case 'u':
				end := strings.IndexByte(src[i:], '}')
				if !strings.HasPrefix(src[i:], "{") || end < 2 || end > 9 {
					return "", 0, fmt.Errorf(`invalid \u{…} escape`)
				}
				n, err := strconv.ParseUint(src[i+1:i+end], 16, 32)
				if err != nil || !utf8.ValidRune(rune(n)) {
					return "", 0, fmt.Errorf(`invalid \u{%s} escape`, src[i+1:i+end])
				}
				b.WriteRune(rune(n))
				i += end + 1
			default:
				return "", 0, fmt.Errorf(`invalid escape \%c`, e)
			}
		default:
			b.WriteByte(c)
			i++
		}
	}
	return "", 0, fmt.Errorf("unterminated string literal")
}
