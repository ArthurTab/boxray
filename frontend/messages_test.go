package frontend

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var (
	code = regexp.MustCompile(`^[a-z_]*$`)
	verb = regexp.MustCompile(`%[a-z]`)
)

// composed are texts that the code puts together in a way that messages cannot see.
var composed = []string{
	"%s in %s: %s", "%s in a container: %s", "%s in a process: %s", "%s in container %s: %s", "%s or %s",
	"limited by address", "limited by address, firewall", "limited by address, firewall, proxy", "limited by address, proxy",
	"limited by firewall", "limited by firewall, proxy", "limited by proxy",
}

// format gives the English text that an expression makes, with a verb of fmt for
// what is only known when it runs.
func format(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.BasicLit:
		if s, err := strconv.Unquote(e.Value); err == nil && e.Kind == token.STRING {
			return s
		}
	case *ast.BinaryExpr:
		return format(e.X) + format(e.Y)
	case *ast.CallExpr:
		if f, ok := e.Fun.(*ast.SelectorExpr); ok && f.Sel.Name == "Sprintf" {
			return format(e.Args[0])
		}
	}
	return "%s"
}

// messages finds the texts in English that a result can have: diagnostics, and how
// boxray knows about a link. It goes by the names of what takes them.
func messages(t *testing.T) []string {
	t.Helper()
	var found []string
	add := func(e ast.Expr) {
		if s := format(e); !code.MatchString(s) && strings.Trim(s, "%s: ") != "" {
			found = append(found, s)
		}
	}
	err := filepath.WalkDir("../internal", func(path string, _ fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.KeyValueExpr:
				if key, ok := n.Key.(*ast.Ident); ok && (key.Name == "Message" || key.Name == "Fix") {
					add(n.Value)
				}
			case *ast.CompositeLit:
				if kind, ok := n.Type.(*ast.Ident); ok && kind.Name == "Evidence" && len(n.Elts) == 2 {
					if s := format(n.Elts[1]); s != "%s" && s != "limited by %s" {
						found = append(found, s)
					}
				}
			case *ast.FuncDecl:
				if n.Name.Name == "nothing" { // a part of other messages
					ast.Inspect(n, func(n ast.Node) bool {
						if r, ok := n.(*ast.ReturnStmt); ok {
							add(r.Results[0])
						}
						return true
					})
				}
			case *ast.CallExpr:
				name := ""
				switch f := n.Fun.(type) {
				case *ast.Ident:
					name = f.Name
				case *ast.SelectorExpr:
					name = f.Sel.Name
				}
				if slices.Contains([]string{"warn", "Warn", "Inform", "diagnose", "note", "unknown", "fail"}, name) {
					for _, arg := range n.Args {
						add(arg)
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(found)
	return slices.Compact(found)
}

// A message without a translation shows in English in the middle of another language.
func TestMessagesAreTranslated(t *testing.T) {
	want := append(messages(t), composed...)
	files, err := filepath.Glob("src/i18n/messages/*.json")
	if err != nil || len(files) == 0 || len(want) < 90 {
		t.Fatalf("%d files, %d messages, %v", len(files), len(want), err)
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var translations map[string]string
		if err := json.Unmarshal(data, &translations); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		for _, m := range want {
			text, ok := translations[m]
			if !ok {
				t.Errorf("%s: missing: %q", file, m)
			}
			for i := range verb.FindAllString(m, -1) {
				if ok && !strings.Contains(text, "{"+strconv.Itoa(i)+"}") {
					t.Errorf("%s: %q leaves out value %d", file, m, i)
				}
			}
			delete(translations, m)
		}
		for m := range translations {
			t.Errorf("%s: boxray no longer writes %q", file, m)
		}
	}
}

// The page translates these codes.
func TestRefusalsAreTranslated(t *testing.T) {
	source, err := os.ReadFile("../internal/ui/machines.go")
	if err != nil {
		t.Fatal(err)
	}
	codes := regexp.MustCompile(`refuse\(w, http\.\w+, "(\w+)"`).FindAllSubmatch(source, -1)
	if len(codes) < 5 {
		t.Fatalf("found %d codes", len(codes))
	}
	data, err := os.ReadFile("src/i18n/lang/en.json") // another test compares the languages
	if err != nil {
		t.Fatal(err)
	}
	var texts struct {
		Machines struct{ Errors map[string]string }
	}
	if err := json.Unmarshal(data, &texts); err != nil {
		t.Fatal(err)
	}
	for _, c := range codes {
		if texts.Machines.Errors[string(c[1])] == "" {
			t.Errorf("no text for the code %q", c[1])
		}
	}
}
