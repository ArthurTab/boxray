package collector

import (
	"context"
	"path"
	"regexp"
	"strings"

	"github.com/ArthurTab/boxray/internal/host"
)

// User is an account of the machine.
type User struct {
	Name string
	UID  string
	Home string
}

var userName = regexp.MustCompile(`^[\p{L}\p{N}_][\p{L}\p{N}_.@-]{0,63}\$?$`)

// Users reads the accounts of the machine from /etc/passwd.
func Users(ctx context.Context, h host.Host) (users []User, err error) {
	data, err := h.ReadFile(ctx, "/etc/passwd")
	if err != nil {
		return nil, err
	}
	for line := range strings.Lines(string(data)) {
		// name:password:uid:gid:comment:home:shell
		f := strings.Split(strings.TrimSpace(line), ":")
		if len(f) == 7 && userName.MatchString(f[0]) && path.IsAbs(f[5]) {
			users = append(users, User{Name: f[0], UID: f[2], Home: path.Clean(f[5])})
		}
	}
	return users, nil
}
