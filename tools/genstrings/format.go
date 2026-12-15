// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

package main

import (
	"fmt"
	"strconv"
	"strings"
)

// spec is one printf-style specifier of a String(format:) text.
type spec struct {
	Text string // as written, e.g. "%1$@", "%ld", "%%"
	Pos  int    // explicit argument number of "%n$…", else 0
	Conv string // length modifier + conversion ("@", "ld"); "%" for "%%"; "" if invalid
}

const (
	specFlags   = "-+ #0'"
	specConvs   = "@dDiuUxXoOfFeEgGaAcCsSp"
	specLengths = "hlqLztj"
)

// parseSpecs returns the specifiers of a format text in order.
func parseSpecs(s string) []spec {
	var out []spec
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			continue
		}
		start := i
		i++
		if i < len(s) && s[i] == '%' {
			out = append(out, spec{Text: "%%", Conv: "%"})
			continue
		}
		pos := 0
		if j := i; j < len(s) && s[j] >= '1' && s[j] <= '9' {
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
			if j < len(s) && s[j] == '$' {
				pos, _ = strconv.Atoi(s[i:j])
				i = j + 1
			}
		}
		for i < len(s) && strings.IndexByte(specFlags, s[i]) >= 0 {
			i++
		}
		for i < len(s) && (s[i] == '*' || (s[i] >= '0' && s[i] <= '9')) {
			i++
		}
		if i < len(s) && s[i] == '.' {
			i++
			for i < len(s) && (s[i] == '*' || (s[i] >= '0' && s[i] <= '9')) {
				i++
			}
		}
		lenStart := i
		for i < len(s) && strings.IndexByte(specLengths, s[i]) >= 0 && i-lenStart < 2 {
			i++
		}
		if i < len(s) && strings.IndexByte(specConvs, s[i]) >= 0 {
			conv := s[lenStart : i+1]
			if strings.HasSuffix(conv, "i") {
				conv = conv[:len(conv)-1] + "d" // %i is %d
			}
			out = append(out, spec{Text: s[start : i+1], Pos: pos, Conv: conv})
			continue
		}
		end := i + 1
		if end > len(s) {
			end = len(s)
		}
		out = append(out, spec{Text: s[start:end], Pos: pos})
		i = end - 1
	}
	return out
}

// formatSignature describes what a format text needs from String(format:):
// the conversion of each argument by argument number (so "%@ %ld" and
// "%2$ld %1$@" are the same), the number of "%%", the number of invalid
// "%" sequences (a stray "%" in a text without arguments) and inconsistent
// use of arguments. Two texts are interchangeable when their signatures are
// equal.
func formatSignature(s string) string {
	specs := parseSpecs(s)
	args := map[int]string{}
	var problems []string
	percent, invalid, next, positional, sequential := 0, 0, 0, false, false
	for _, sp := range specs {
		switch {
		case sp.Conv == "%":
			percent++
			continue
		case sp.Conv == "":
			invalid++
			continue
		}
		n := sp.Pos
		if n == 0 {
			sequential = true
			next++
			n = next
		} else {
			positional = true
		}
		if prev, ok := args[n]; ok && prev != sp.Conv {
			problems = append(problems, fmt.Sprintf("argument %d used as %%%s and %%%s", n, prev, sp.Conv))
		}
		args[n] = sp.Conv
	}
	if positional && sequential {
		problems = append(problems, "positional and plain specifiers mixed")
	}
	var b strings.Builder
	b.WriteString("args(")
	for n := 1; len(args) > 0 && n <= maxKey(args); n++ {
		if n > 1 {
			b.WriteByte(' ')
		}
		if c, ok := args[n]; ok {
			b.WriteString("%" + c)
		} else {
			b.WriteString("?") // a gap: argument n is never used
		}
	}
	fmt.Fprintf(&b, ") %%%%×%d invalid×%d", percent, invalid)
	for _, p := range problems {
		b.WriteString("; " + p)
	}
	return b.String()
}

func maxKey(m map[int]string) int {
	max := 0
	for k := range m {
		if k > max {
			max = k
		}
	}
	return max
}

// specList lists the specifiers of s for messages, e.g. "%@, %ld".
func specList(s string) string {
	specs := parseSpecs(s)
	if len(specs) == 0 {
		return "none"
	}
	texts := make([]string, len(specs))
	for i, sp := range specs {
		texts[i] = sp.Text
	}
	return strings.Join(texts, ", ")
}
