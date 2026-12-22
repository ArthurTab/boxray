package collector

import (
	"errors"
	"path"
	"strings"

	"github.com/BurntSushi/toml"
	"go.yaml.in/yaml/v3"
)

const (
	// maxTOML and maxBrackets protect from the TOML parser, which calls itself
	// for each bracket: a file of "[" would end the whole program, as no recover
	// catches an exhausted stack.
	maxTOML     = 512 << 10
	maxBrackets = 64
)

var errSyntax = errors.New("syntax error")

// Decode reads YAML, or TOML when name says so. What it understood before an error
// is kept. The error never holds that of the parser, which quotes the file.
func Decode(name string, data []byte, into any) error {
	var err error
	if path.Ext(name) == ".toml" {
		if len(data) > maxTOML || nesting(string(data)) > maxBrackets {
			return errSyntax
		}
		err = toml.Unmarshal(data, into)
	} else {
		err = yaml.Unmarshal(data, into)
	}
	if err != nil {
		return errSyntax
	}
	return nil
}

// nesting returns how deep the brackets of a TOML file go, those in strings and
// comments aside.
func nesting(s string) (deepest int) {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '[', '{':
			depth++
			deepest = max(deepest, depth)
		case ']', '}':
			depth = max(0, depth-1)
		case '#':
			end := strings.IndexByte(s[i:], '\n')
			if end < 0 {
				return deepest
			}
			i += end
		case '"', '\'':
			quote := string(c)
			long := strings.HasPrefix(s[i:], strings.Repeat(quote, 3))
			if long {
				quote = strings.Repeat(quote, 3)
			}
			for i += len(quote); i < len(s) && !strings.HasPrefix(s[i:], quote); i++ {
				if s[i] == '\n' && !long {
					break // not closed: what follows counts
				}
				if s[i] == '\\' && c == '"' {
					i++
				}
			}
			if i < len(s) && s[i] != '\n' {
				i += len(quote) - 1
			}
		}
	}
	return deepest
}
