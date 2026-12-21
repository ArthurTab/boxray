package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// outputFile replaces path in one step, so that an interrupted scan neither
// leaves half a file nor destroys the previous result.
type outputFile struct {
	*os.File
	path string
}

// createOutput fails if path cannot be written, before any scanning is done.
func createOutput(path string) (*outputFile, error) {
	// The rename would replace the target itself: a device when run as root, or
	// a link rather than the file it points to.
	st, err := os.Lstat(path)
	if err == nil && !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%s exists and is not a regular file", path)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	// CreateTemp uses mode 0600, which the result keeps.
	f, err := os.CreateTemp(filepath.Dir(path), ".boxray-*.tmp")
	if err != nil {
		return nil, err
	}
	return &outputFile{f, path}, nil
}

func (o *outputFile) commit() error {
	if err := errors.Join(o.Sync(), o.Close()); err != nil {
		return err
	}
	return os.Rename(o.Name(), o.path)
}

// discard removes the temporary file. It does nothing after commit.
func (o *outputFile) discard() {
	_ = o.Close()
	_ = os.Remove(o.Name())
}
