package nginx

import (
	"errors"
	"strings"
)

var errSyntax = errors.New("syntax error")

type directive struct {
	name  string
	args  []string
	block []directive
}

// parse returns the directives it understood; ok is false if there was more.
// include returns the content of other files, which takes the place of the
// directive.
func parse(data []byte, include func(pattern string) []directive) (ds []directive, ok bool) {
	p := parser{rest: string(data), include: include}
	ds = p.block(0)
	return ds, !p.failed && strings.TrimSpace(p.rest) == ""
}

type parser struct {
	rest    string
	include func(string) []directive
	failed  bool
}

// maxNesting is far above what nginx configurations need.
const maxNesting = 100

func (p *parser) block(depth int) (ds []directive) {
	var words []string
	for {
		word, quoted, more := p.next()
		if !more {
			p.failed = p.failed || depth > 0 || len(words) > 0
			return ds
		}
		if quoted || word != ";" && word != "{" && word != "}" {
			words = append(words, word)
			continue
		}
		if word == "}" {
			p.failed = p.failed || depth == 0 || len(words) > 0
			return ds
		}
		if len(words) == 0 {
			p.failed = true
			if word == "{" {
				return ds
			}
			continue
		}
		d := directive{name: words[0], args: words[1:]}
		words = nil
		switch {
		case word == ";" && d.name == "include" && len(d.args) == 1:
			ds = append(ds, p.include(d.args[0])...)
			continue
		case word == "{" && strings.HasSuffix(d.name, "_by_lua_block"):
			p.skipLua() // only that it is there matters
		case word == "{" && depth >= maxNesting:
			p.failed, p.rest = true, ""
			return ds
		case word == "{":
			d.block = p.block(depth + 1)
		}
		ds = append(ds, d)
	}
}

// skipLua jumps after the brace that ends a block of code.
//
// ponytail: braces in Lua strings and comments are counted too. An unbalanced one
// gives a parse_error.
func (p *parser) skipLua() {
	for open := 1; open > 0; {
		i := strings.IndexAny(p.rest, "{}")
		if i < 0 {
			p.failed, p.rest = true, ""
			return
		}
		if p.rest[i] == '{' {
			open++
		} else {
			open--
		}
		p.rest = p.rest[i+1:]
	}
}

// next returns a word, or one of ; { }.
func (p *parser) next() (word string, quoted, ok bool) {
	for {
		p.rest = strings.TrimLeft(p.rest, " \t\r\n")
		if !strings.HasPrefix(p.rest, "#") {
			break
		}
		_, p.rest, _ = strings.Cut(p.rest, "\n")
	}
	if p.rest == "" {
		return "", false, false
	}
	if c := p.rest[0]; c == ';' || c == '{' || c == '}' {
		p.rest = p.rest[1:]
		return string(c), false, true
	}
	var b strings.Builder
	quote := byte(0)
	i := 0
	if c := p.rest[0]; c == '"' || c == '\'' {
		quote, i = c, 1
	}
	for ; i < len(p.rest); i++ {
		c := p.rest[i]
		switch {
		case c == '\\' && i+1 < len(p.rest):
			// Only these lose the backslash; it matters in regular expressions.
			if next := p.rest[i+1]; !strings.ContainsRune(`"'\ ;{}`, rune(next)) {
				b.WriteByte(c)
			}
			i++
			b.WriteByte(p.rest[i])
		case quote != 0 && c == quote:
			p.rest = p.rest[i+1:]
			return b.String(), true, true
		case quote == 0 && c == '$' && i+1 < len(p.rest) && p.rest[i+1] == '{': // ${name}
			b.WriteString("${")
			i++
			for i+1 < len(p.rest) && p.rest[i+1] != '}' && !strings.ContainsRune(" \t\r\n;", rune(p.rest[i+1])) {
				i++
				b.WriteByte(p.rest[i])
			}
			if i+1 < len(p.rest) && p.rest[i+1] == '}' {
				i++
				b.WriteByte('}')
			}
		case quote == 0 && strings.IndexByte(" \t\r\n;{", c) >= 0:
			p.rest = p.rest[i:]
			return b.String(), false, true
		default:
			b.WriteByte(c)
		}
	}
	p.failed = p.failed || quote != 0
	p.rest = ""
	return b.String(), quote != 0, true
}
