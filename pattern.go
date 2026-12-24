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

// dialectCompatible scans the expression and rejects syntax whose meaning or
// validity differs between Go RE2 and ECMA-262.
func dialectCompatible(expr string) bool {
	depth := 0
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
		case ')':
			if depth == 0 {
				return false
			}
			depth--
			i += size
		case '[':
			next, ok := scanClass(expr, i)
			if !ok {
				return false
			}
			i = next
		case '.':
			// Dot matches different line terminators in the two dialects.
			return false
		case '{':
			next, ok := scanQuantifier(expr, i)
			if !ok {
				return false
			}
			i = next
		case ']', '}':
			return false
		case '^', '$', '*', '+', '?', '|':
			i += size
		default:
			if r < 0x20 || r == 0x7f {
				return false
			}
			i += size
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
	case '^', '$', '.', '*', '+', '?', '(', ')', '[', ']', '{', '}', '|', '/', '\\':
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
