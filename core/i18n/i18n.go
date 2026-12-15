// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

// Package i18n translates the user interface.
//
// The Turkish text in the source code is the message key, gettext style:
//
//	label := i18n.T("Bağlan")
//	msg := i18n.Tf("%d dosya gönderildi", n)
//
// Turkish needs no catalog; the other languages have one map each
// (catalog_<code>.go). A message missing from a catalog falls back to the
// Turkish text, and TestCatalogsComplete fails, so a missing translation is
// caught before release. Text that must be marked for translation but is
// translated later (a table built at start-up, say) is wrapped in N.
package i18n

import (
	"fmt"
	"strings"
	"sync/atomic"
)

// Source is the language the message keys are written in.
const Source = "tr"

// Language is one selectable UI language.
type Language struct {
	Code string // ISO 639-1
	Name string // its own name, as shown in the language menu
}

// Languages lists the UI languages in menu order.
var Languages = []Language{
	{"tr", "Türkçe"},
	{"en", "English"},
	{"de", "Deutsch"},
	{"ru", "Русский"},
	{"az", "Azərbaycanca"},
}

var catalogs = map[string]map[string]string{
	"en": catalogEN,
	"de": catalogDE,
	"ru": catalogRU,
	"az": catalogAZ,
}

type state struct {
	code string
	cat  map[string]string
}

var current atomic.Pointer[state]

func init() { current.Store(&state{code: Source}) }

// Supported reports whether code is one of Languages.
func Supported(code string) bool {
	for _, l := range Languages {
		if l.Code == code {
			return true
		}
	}
	return false
}

// Set switches the language. Unknown codes select English.
func Set(code string) {
	code = strings.ToLower(strings.TrimSpace(code))
	if !Supported(code) {
		code = "en"
	}
	current.Store(&state{code: code, cat: catalogs[code]})
}

// Current returns the active language code.
func Current() string { return current.Load().code }

// T translates a message.
func T(msg string) string {
	if s := current.Load(); s.cat != nil {
		if t, ok := s.cat[msg]; ok && t != "" {
			return t
		}
	}
	return msg
}

// Tf translates a format string and formats it.
func Tf(format string, args ...any) string {
	return fmt.Sprintf(T(format), args...)
}

// Has reports whether the catalog of code translates msg (always true for
// the source language).
func Has(code, msg string) bool {
	if code == Source {
		return true
	}
	t, ok := catalogs[code][msg]
	return ok && t != ""
}

// N marks msg for translation without translating it; pass the value to T
// where it is shown.
func N(msg string) string { return msg }

// E returns an error whose message is translated each time it is read, for
// package-level sentinel errors created before the language is chosen.
// Compare it with errors.Is as usual.
func E(msg string) error { return &lazyError{msg} }

type lazyError struct{ msg string }

func (e *lazyError) Error() string { return T(e.msg) }
