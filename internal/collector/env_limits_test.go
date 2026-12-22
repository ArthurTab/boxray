package collector

import (
	"strings"
	"testing"

	"github.com/ArthurTab/boxray/internal/fact"
)

// The owner of a container writes its variables.
func TestDependenciesAreLimited(t *testing.T) {
	env := []string{"LONG=redis://" + strings.Repeat("a,", 1<<20)}
	if got := Dependencies(fact.Ref{}, "", env); len(got) != 0 {
		t.Errorf("got %d from a long value", len(got))
	}
	for _, name := range strings.Split("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz", "") {
		env = append(env, name+"=redis://"+strings.Repeat("a,", 900))
	}
	if got := Dependencies(fact.Ref{}, "", env); len(got) != maxDependencies {
		t.Errorf("got %d", len(got))
	}
}
