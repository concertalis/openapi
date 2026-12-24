package openapi

import (
	"regexp"
	"unicode/utf8"
)

// safePattern reports whether expr can be published as a JSON Schema pattern
// without changing its meaning. Go and ECMA-262 regular expressions differ in
// escapes, dot matching and extension syntax, so only a small, strict subset
// that means the same in both dialects is accepted.
func safePattern(expr string) bool {
	if expr == "" || !utf8.ValidString(expr) || !dialectCompatible(expr) {
		return false
	}
	_, err := regexp.Compile(expr)
	return err == nil
}

// dialectPosition tracks whether the next token may carry a quantifier.
type dialectPosition uint8

const (
	// dialectNoAtom is the start, after (, after |, or after an anchor. A
	// repetition here is invalid in ECMA-262.
	dialectNoAtom dialectPosition = iota
	// dialectAtom is a literal, class, escape or closed group, which a
	// quantifier may repeat.
	dialectAtom
	// dialectQuantified is a repetition that may still be made lazy by ?.
	dialectQuantified
	// dialectLazy is a completed lazy repetition.
	dialectLazy
)

// dialectCompatible scans the expression and rejects syntax whose meaning or
// validity differs between Go RE2 and ECMA-262.
func dialectCompatible(expr string) bool {
	depth := 0
	position := dialectNoAtom
	for i := 0; i < len(expr); {
		r, size := utf8.DecodeRuneInString(expr[i:])
		switch r {
		case '\\':
			i += size
			if i >= len(expr) {
				return false
			}
			escaped, escSize := utf8.DecodeRuneInString(expr[i:])
			if !allowedEscapeOutsideClass(escaped) {
				return false
			}
			i += escSize
			position = dialectAtom
		case '(':
			i += size
			if i < len(expr) && expr[i] == '?' {
				if i+1 < len(expr) && expr[i+1] == ':' {
					i += 2
				} else {
					return false
				}
			}
			depth++
			position = dialectNoAtom
		case ')':
			if depth == 0 {
				return false
			}
			depth--
			i += size
			position = dialectAtom
		case '[':
			next, ok := scanClass(expr, i)
			if !ok {
				return false
			}
			i = next
			position = dialectAtom
		case '.':
			// Dot matches different line terminators in the two dialects.
			return false
		case '{':
			next, ok := scanQuantifier(expr, i)
			if !ok || position != dialectAtom {
				return false
			}
			i = next
			position = dialectQuantified
		case '*', '+':
			if position != dialectAtom {
				return false
			}
			i += size
			position = dialectQuantified
		case '?':
			switch position {
			case dialectAtom:
				position = dialectQuantified
			case dialectQuantified:
				position = dialectLazy
			default:
				return false
			}
			i += size
		case '|':
			i += size
			position = dialectNoAtom
		case '^', '$':
			i += size
			position = dialectNoAtom
		case ']', '}':
			return false
		default:
			if r < 0x20 || r == 0x7f {
				return false
			}
			i += size
			position = dialectAtom
		}
	}
	return depth == 0
}

func scanClass(expr string, start int) (int, bool) {
	i := start + 1
	if i >= len(expr) {
		return 0, false
	}
	if expr[i] == '^' {
		i++
	}
	first := true
	for i < len(expr) {
		r, size := utf8.DecodeRuneInString(expr[i:])
		if r == ']' {
			if first {
				return 0, false
			}
			return i + size, true
		}
		if r == '\\' {
			i += size
			if i >= len(expr) {
				return 0, false
			}
			escaped, escSize := utf8.DecodeRuneInString(expr[i:])
			if !allowedEscapeInClass(escaped) {
				return 0, false
			}
			i += escSize
			first = false
			continue
		}
		if r == '[' || r < 0x20 || r == 0x7f {
			return 0, false
		}
		i += size
		first = false
	}
	return 0, false
}

func scanQuantifier(expr string, start int) (int, bool) {
	i := start + 1
	digits := 0
	for i < len(expr) && expr[i] >= '0' && expr[i] <= '9' {
		i++
		digits++
	}
	if digits == 0 {
		return 0, false
	}
	if i < len(expr) && expr[i] == ',' {
		i++
		for i < len(expr) && expr[i] >= '0' && expr[i] <= '9' {
			i++
		}
	}
	if i >= len(expr) || expr[i] != '}' {
		return 0, false
	}
	return i + 1, true
}

func allowedEscapeOutsideClass(r rune) bool {
	switch r {
	case '^', '$', '.', '*', '+', '?', '(', ')', '[', ']', '{', '}', '|', '/', '\\',
		'd', 'D', 'w', 'W':
		return true
	default:
		return false
	}
}

func allowedEscapeInClass(r rune) bool {
	if allowedEscapeOutsideClass(r) {
		return true
	}
	return r == '-'
}
