package host

import (
	"os"
	"slices"
	"strconv"
	"syscall"
)

const oPath = 0x200000 // O_PATH, which package syscall lacks

// kernelFS are the types of procfs, sysfs, tracefs and debugfs. /proc/<pid>/root
// leads to files mounted for that process only, so a path does not tell.
var kernelFS = []int64{0x9fa0, 0x62656572, 0x74726163, 0x64626720}

// openRegular opens a file if it is a regular one, outside kernel file systems.
// O_PATH designates the file without opening it, which has side effects on some
// devices. It is then opened through that descriptor: the owner of the path has
// no occasion to replace it after the check.
func openRegular(name string) (*os.File, error) {
	handle, err := os.OpenFile(name, oPath, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = handle.Close() }()
	st, err := handle.Stat()
	if err != nil {
		return nil, err
	}
	var fs syscall.Statfs_t
	if err := syscall.Fstatfs(int(handle.Fd()), &fs); err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || slices.Contains(kernelFS, int64(fs.Type)) { //nolint:unconvert // int32 on some platforms
		return nil, errNotRegular
	}
	return os.Open("/proc/self/fd/" + strconv.Itoa(int(handle.Fd())))
}
