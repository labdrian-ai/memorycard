// Package names finds the names a text holds by their shape (flags, files,
// paths, codes, identifiers) and the names of a memory by where each is found.
// It is pure: no store, no I/O.
package names

import (
	"regexp"
	"strings"
)

// Kind is the shape of a name.
type Kind string

const (
	Flag        Kind = "flag"
	File        Kind = "file"
	Path        Kind = "path"
	Code        Kind = "code"
	UpperHyphen Kind = "upper-hyphen"
	UpperSnake  Kind = "upper_snake"
	UpperWord   Kind = "upperword"
	Dotted      Kind = "dotted"
	Camel       Kind = "camel"
	Snake       Kind = "snake"
	Kebab       Kind = "kebab"
	// Word is a word of 3+ characters inside a backtick span that has no other shape.
	Word Kind = "word"
	// Key is the name a topic key gives.
	Key Kind = "key"
)

var (
	spanRe       = regexp.MustCompile("`([^`\n]{2,80})`")
	tokenRe      = regexp.MustCompile(`--?[a-z][a-z0-9-]+|[A-Za-z_][A-Za-z0-9_]*(?:[-./:][A-Za-z0-9_]+)*`)
	fileRe       = regexp.MustCompile(`(?i)\.(go|md|ts|tsx|js|sh|py|cbl|cpy|cob|json|sql|yml|yaml|toml|xfd|csv|txt|bak|db)$`)
	codeRe       = regexp.MustCompile(`^[A-Z]{2,}[0-9]+[A-Z0-9]*$`)
	upperHypRe   = regexp.MustCompile(`^[A-Z0-9]+(?:-[A-Z0-9]+)+$`)
	upperSnakeRe = regexp.MustCompile(`^[A-Z0-9]+(?:_[A-Z0-9]+)+$`)
	upperWordRe  = regexp.MustCompile(`^[A-Z]{4,}$`)
	camelRe      = regexp.MustCompile(`[a-z][A-Z]`)
	kebabRe      = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)+$`)
)

// kindOf returns the shape of a token, or "" when it has none.
func kindOf(w string) Kind {
	switch {
	case strings.HasPrefix(w, "-"):
		return Flag
	case fileRe.MatchString(w):
		return File
	case strings.Contains(w, "/"):
		return Path
	case codeRe.MatchString(w):
		return Code
	case upperHypRe.MatchString(w):
		return UpperHyphen
	case upperSnakeRe.MatchString(w):
		return UpperSnake
	case upperWordRe.MatchString(w):
		return UpperWord
	case strings.ContainsAny(w, ".:"):
		return Dotted
	case camelRe.MatchString(w):
		return Camel
	case strings.Contains(w, "_"):
		return Snake
	case kebabRe.MatchString(w):
		return Kebab
	}
	return ""
}

// In returns the names text holds, lower-cased with leading dashes stripped,
// each with the kind first found for it.
func In(text string) map[string]Kind {
	out := map[string]Kind{}
	set := func(w string, k Kind) {
		n := strings.TrimLeft(strings.ToLower(w), "-")
		if _, ok := out[n]; !ok {
			out[n] = k
		}
	}
	for _, m := range spanRe.FindAllStringSubmatch(text, -1) {
		for _, w := range tokenRe.FindAllString(m[1], -1) {
			k := kindOf(w)
			if k == "" && len(w) >= 3 {
				k = Word
			}
			if k != "" {
				set(w, k)
			}
		}
	}
	for _, w := range tokenRe.FindAllString(text, -1) {
		if k := kindOf(w); k != "" && len(w) >= 4 {
			set(w, k)
		}
	}
	return out
}

// Place is where a name was found; the values combine as bits.
type Place uint8

const (
	Title Place = 1 << iota
	Body
	TopicKey
)

// Found is a name's kind and the places it was found in.
type Found struct {
	Kind   Kind
	Places Place
}

// BodyRunes is how much of a body is read: the embed window
// (memory.EmbedBodyRunes is 1500; package memory will import this one).
const BodyRunes = 1500

// Of returns the names of one memory with where each was found.
func Of(title, body, topicKey string) map[string]Found {
	out := map[string]Found{}
	for n, k := range In(title) {
		out[n] = Found{Kind: k, Places: Title}
	}
	if r := []rune(body); len(r) > BodyRunes {
		body = string(r[:BodyRunes])
	}
	for n, k := range In(body) {
		if f, ok := out[n]; ok {
			f.Places |= Body
			out[n] = f
		} else {
			out[n] = Found{Kind: k, Places: Body}
		}
	}
	if n := KeyName(topicKey); n != "" {
		if f, ok := out[n]; ok {
			f.Places |= TopicKey
			out[n] = f
		} else {
			out[n] = Found{Kind: Key, Places: TopicKey}
		}
	}
	return out
}

// KeyName returns the name a topic key gives: its first two "/"-separated
// segments, lower-cased ("" for an empty key).
func KeyName(topicKey string) string {
	if topicKey == "" {
		return ""
	}
	parts := strings.Split(topicKey, "/")
	if len(parts) > 2 {
		parts = parts[:2]
	}
	return strings.ToLower(strings.Join(parts, "/"))
}
