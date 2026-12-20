package rasp

import (
	"context"
	"strings"
)

// CheckSQL sees the PostgreSQL statement template only. Bound values, including
// arbitrary model input, are never interpolated, inspected or retained.
func (g *Guard) CheckSQL(ctx context.Context, query string) error {
	if g != nil {
		if r := sqlRule(query); r != noMatch {
			return g.match(ctx, r, "postgres")
		}
	}
	return nil
}

// Inspect the subset of PostgreSQL syntax relevant to runtime policy, not
// general SQL correctness. Normal application queries are single statements.
func sqlRule(query string) rule {
	s := sqlTokens(query)
	first := s.next()
	for first == ";" {
		first = s.next()
	}
	if first == "" {
		return noMatch
	}
	switch {
	case equalAny(first, "COPY", "DO", "LOAD", "GRANT", "REVOKE"):
		// Bulk ingestion uses pgx.CopyFrom, never textual COPY.
		return sqlPrivileged
	case strings.EqualFold(first, "SET"):
		head := s
		token := head.next()
		if equalAny(token, "LOCAL", "SESSION") {
			token = head.next()
		}
		if equalAny(token, "ROLE", "AUTHORIZATION") {
			return sqlPrivileged
		}
	case equalAny(first, "CREATE", "ALTER", "DROP"):
		head := s
		object := head.next()
		if strings.EqualFold(object, "OR") && strings.EqualFold(head.next(), "REPLACE") {
			object = head.next()
		}
		if equalAny(object, "SYSTEM", "ROLE", "USER", "DATABASE", "EXTENSION", "FUNCTION", "PROCEDURE", "LANGUAGE") {
			return sqlPrivileged
		}
	}
	// Most templates consist only of placeholders and ordinary functions.
	// Avoid lexing the entire VALUES list unless a rule can actually match.
	if !strings.Contains(string(s), ";") && !mayCallSensitiveFunction(string(s)) {
		return noMatch
	}
	var ended, sensitive bool
	for token := s.next(); token != ""; token = s.next() {
		if token == ";" {
			ended = true
			continue
		}
		if ended {
			return sqlMultiple
		}
		if sensitive && token == "(" {
			return sqlFunction
		}
		sensitive = isSensitiveFunction(token)
	}
	return noMatch
}

// Every function in isSensitiveFunction starts with pg_, lo_ or dblink.
// Use the same ASCII case folding here; skip quoted content only in the lexer.
func mayCallSensitiveFunction(q string) bool {
	if !strings.Contains(q, "(") {
		return false
	}
	for i := 0; i+6 <= len(q); i++ {
		switch q[i] | 0x20 {
		case 'p':
			if q[i+1]|0x20 == 'g' && q[i+2] == '_' {
				return true
			}
		case 'l':
			if q[i+1]|0x20 == 'o' && q[i+2] == '_' {
				return true
			}
		case 'd':
			if q[i+1]|0x20 == 'b' && strings.EqualFold(q[i:i+6], "dblink") {
				return true
			}
		}
	}
	return false
}

func isSensitiveFunction(name string) bool {
	if len(name) < 6 {
		return false
	}
	switch name[0] {
	case 'p', 'P':
		return name[2] == '_' && equalAny(name,
			"pg_read_file", "pg_read_binary_file", "pg_ls_dir", "pg_stat_file",
			"pg_sleep", "pg_sleep_for", "pg_sleep_until", "pg_terminate_backend", "pg_cancel_backend")
	case 'l', 'L':
		return equalAny(name, "lo_import", "lo_export")
	case 'd', 'D':
		return equalAny(name, "dblink", "dblink_connect", "dblink_connect_u", "dblink_exec")
	}
	return false
}

func equalAny(word string, choices ...string) bool {
	for _, choice := range choices {
		if len(word) == len(choice) && strings.EqualFold(word, choice) {
			return true
		}
	}
	return false
}

// Tokens are slices of the input or fixed markers. A single pass uses constant
// auxiliary space even for nested comments and large batched writes.
type sqlTokens string

func (s *sqlTokens) next() string {
	for len(*s) > 0 {
		q := string(*s)
		switch {
		case q[0] == ' ' || q[0] == '\t' || q[0] == '\n' || q[0] == '\r' || q[0] == '\f' || q[0] == '\v':
			*s = (*s)[1:]
		case strings.HasPrefix(q, "--"):
			end := strings.IndexAny(q, "\r\n")
			if end < 0 {
				*s = ""
				return ""
			}
			*s = (*s)[end+1:]
		case strings.HasPrefix(q, "/*"):
			*s = (*s)[skipComment(q):]
		case q[0] == '\'' || strings.HasPrefix(q, "E'") || strings.HasPrefix(q, "e'"):
			escape := q[0] != '\''
			if escape {
				q = q[1:]
			}
			*s = sqlTokens(q[skipQuoted(q, escape):])
			return "?"
		case q[0] == '"':
			end := skipQuoted(q, false)
			*s = (*s)[end:]
			// A quoted function name is still callable. Never turn quoted
			// punctuation into a statement boundary.
			if end > 2 && isIdentStart(q[1]) {
				return q[1 : end-1]
			}
			return "?"
		case q[0] == '$':
			*s = (*s)[skipDollar(q):]
			return "?"
		case isIdentStart(q[0]):
			end := 1
			for end < len(q) && (isIdentPart(q[end]) || q[end] == '$') {
				end++
			}
			*s = (*s)[end:]
			return q[:end]
		default:
			*s = (*s)[1:]
			return q[:1]
		}
	}
	return ""
}

func isIdentStart(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

func isIdentPart(c byte) bool {
	return isIdentStart(c) || c >= '0' && c <= '9'
}

func skipComment(q string) int {
	depth := 1
	i := 2
	for i+1 < len(q) {
		switch q[i : i+2] {
		case "/*":
			depth++
			i += 2
		case "*/":
			depth--
			i += 2
			if depth == 0 {
				return i
			}
		default:
			i++
		}
	}
	return len(q)
}

func skipQuoted(q string, escape bool) int {
	for i := 1; i < len(q); i++ {
		if escape && q[i] == '\\' {
			i++
		} else if q[i] == q[0] {
			if i+1 == len(q) || q[i+1] != q[0] {
				return i + 1
			}
			i++
		}
	}
	return len(q)
}

func skipDollar(q string) int {
	end := 1
	if end < len(q) && isIdentStart(q[end]) {
		for end < len(q) && isIdentPart(q[end]) {
			end++
		}
	}
	if end == len(q) || q[end] != '$' {
		return 1 // positional parameter or a lone '$'
	}
	tag := q[:end+1]
	if i := strings.Index(q[len(tag):], tag); i >= 0 {
		return 2*len(tag) + i
	}
	return len(q)
}
