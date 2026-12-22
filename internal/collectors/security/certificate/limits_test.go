package certificate

import (
	"context"
	"fmt"
	"io/fs"
	"testing"

	"github.com/ArthurTab/boxray/internal/host"
)

// crowded has far too many directories, all empty.
type crowded struct {
	host.FS
	calls int
}

func (c *crowded) Glob(context.Context, string) (names []string, err error) {
	c.calls++
	for i := range 5000 {
		names = append(names, fmt.Sprintf("/x/a%d.example.com", i))
	}
	return names, nil
}

func (c *crowded) ReadFile(context.Context, string) ([]byte, error) {
	c.calls++
	return nil, fs.ErrNotExist
}

func TestLimit(t *testing.T) {
	files := &crowded{}
	r := reader{ctx: t.Context(), left: maxFiles, room: maxOfOne}
	r.storage(files, "/x", "alice")
	if files.calls > maxOfOne+1 || !r.full || r.left != maxFiles-maxOfOne {
		t.Errorf("%d calls, full: %v, left: %d", files.calls, r.full, r.left)
	}
}
