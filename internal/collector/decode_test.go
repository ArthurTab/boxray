package collector

import (
	"strings"
	"testing"
)

func TestDecode(t *testing.T) {
	var v struct {
		A struct {
			URL string `yaml:"url"`
		} `yaml:"a"`
	}
	for name, data := range map[string]string{"x.toml": "[a]\nurl = \"b\" # [[[", "x.yml": "a: {url: b}"} {
		v.A.URL = ""
		if err := Decode(name, []byte(data), &v); err != nil || v.A.URL != "b" {
			t.Errorf("%s: %+v, %v", name, v, err)
		}
	}
	// Each of these ends the program, or takes minutes, without a limit.
	for _, data := range []string{
		"x=" + strings.Repeat("[", 4<<20),
		"x=" + strings.Repeat("[", 400<<10),
		"x=" + strings.Repeat("{a=", 100<<10),
		"x=" + strings.Repeat("[\"]\",", 80<<10),
		"x=" + strings.Repeat("['''\n]''',", 40<<10),
	} {
		if Decode("x.toml", []byte(data), &v) == nil {
			t.Errorf("%.20s... was accepted", data)
		}
	}
}

func FuzzNesting(f *testing.F) {
	f.Add("a = [\"]\", '''\n]''', \"\\\"]\"] # [")
	f.Fuzz(func(_ *testing.T, s string) { nesting(s) })
}

// The parser keeps each beginning of a key in memory.
func TestDecodeLongKeys(t *testing.T) {
	var v map[string]any
	for _, data := range []string{
		"[" + strings.Repeat("a.", 40<<10) + "a]",
		"x=1 # c\n" + strings.Repeat("a . ", 40<<10) + "a = 1",
		"x={" + strings.Repeat("\"a\".", 40<<10) + "a = 1}",
	} {
		if Decode("x.toml", []byte(data), &v) == nil {
			t.Errorf("%.20s... was accepted", data)
		}
	}
}
