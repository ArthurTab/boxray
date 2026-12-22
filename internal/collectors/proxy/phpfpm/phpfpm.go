// Package phpfpm finds the Unix sockets on which PHP-FPM waits for web servers.
package phpfpm

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collector/proxy"
	"github.com/ArthurTab/boxray/internal/fact"
)

// maxFiles limits the pools of one instance: each takes a round trip.
const maxFiles = 100

// programs maps each program to the directories where its pools can be. The name
// has the version on Debian and Alpine, where several can run.
func programs() map[string][]string {
	all := map[string][]string{
		// RHEL, the official image, Arch
		"php-fpm": {"/etc/php-fpm.d", "/usr/local/etc/php-fpm.d", "/etc/php/php-fpm.d"},
	}
	for _, version := range []string{"5.6", "7.0", "7.1", "7.2", "7.3", "7.4", "8.0", "8.1", "8.2", "8.3", "8.4", "8.5", "8.6"} {
		short := strings.Replace(version, ".", "", 1)
		all["php-fpm"+version] = []string{"/etc/php/" + version + "/fpm/pool.d"}
		all["php-fpm"+short] = []string{"/etc/php" + short + "/php-fpm.d"}
	}
	return all
}

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "phpfpm", Summary: "Unix sockets of PHP-FPM, which web servers send requests to", Phase: collector.Service}
}

func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	var res collector.Result
	found, denied, missing := false, 0, 0
	all := programs()
	for _, name := range slices.Sorted(maps.Keys(all)) {
		for _, inst := range collector.Instances(in, name) {
			found = true
			files, err := pools(ctx, inst, all[name])
			switch {
			case ctx.Err() != nil:
				return res, ctx.Err()
			case errors.Is(err, fs.ErrPermission):
				denied++
			case err != nil:
				missing++
			}
			for _, data := range files {
				for _, path := range parse(data) {
					res.Facts = append(res.Facts, fact.UnixSocket{At: inst.Ref, Path: path})
				}
			}
		}
	}
	if !found {
		return res, collector.ErrAbsent
	}
	warn := func(n int, code, message string) {
		if n > 0 {
			res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{
				Level: collector.LevelWarning, Code: code, Message: fmt.Sprintf(message, n),
			})
		}
	}
	warn(denied, "permission_denied", "the pools of %d PHP-FPM are not readable")
	warn(missing, "unresolved_value", "the pools of %d PHP-FPM are not at any of the usual places")
	return res, nil
}

// pools reads the files of the first directory that has some.
func pools(ctx context.Context, inst collector.Instance, dirs []string) (files [][]byte, err error) {
	failure := fs.ErrNotExist
	for _, dir := range dirs {
		names, err := inst.FS.Glob(ctx, dir+"/*.conf")
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				failure = err
			}
			continue
		}
		if len(names) == 0 {
			continue
		}
		for _, name := range names[:min(len(names), maxFiles)] {
			data, err := inst.FS.ReadFile(ctx, name)
			if err != nil {
				return files, err
			}
			files = append(files, data)
		}
		return files, nil
	}
	return nil, failure
}

// parse returns the Unix sockets of the pools in a file. Nothing else is looked at:
// pools also set environment variables, with passwords.
func parse(data []byte) (paths []string) {
	pool := ""
	for line := range strings.Lines(string(data)) {
		line, _, _ = strings.Cut(strings.TrimSpace(line), ";")
		if name, ok := strings.CutPrefix(line, "["); ok {
			pool, _, _ = strings.Cut(name, "]")
			continue
		}
		key, value, _ := strings.Cut(line, "=")
		if strings.TrimSpace(key) != "listen" {
			continue
		}
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if len(pool) <= 100 {
			value = strings.ReplaceAll(value, "$pool", pool)
		}
		if !strings.HasPrefix(value, "/") {
			continue // a port, which is seen anyway
		}
		if path := proxy.SocketPath(value); path != "" {
			paths = append(paths, path)
		}
	}
	return paths
}
