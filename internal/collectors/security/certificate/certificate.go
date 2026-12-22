// Package certificate reads until when the TLS certificates of the machine are valid.
package certificate

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
	"github.com/ArthurTab/boxray/internal/host"
)

// Each certificate, and each directory, takes a round trip. What root has counts
// apart, so that others cannot use up its share.
const (
	maxFiles = 200 // of root, then of all others
	maxOfOne = 100 // of one user or container
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "certificate", Summary: "Certificates of certbot, acme.sh and Caddy, and when they expire", Phase: collector.Service}
}

// Collect reads certificates, which are public, and never the keys next to them.
//
// Traefik keeps both in one file, which is not read.
func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	r := reader{ctx: ctx, left: maxFiles, room: maxFiles}
	r.certbot(in.Host, "/etc/letsencrypt/live")
	users, usersErr := collector.Users(ctx, in.Host)
	for _, u := range users {
		if u.UID == "0" {
			r.acme(in.Host, u)
		}
	}
	r.left = maxFiles
	r.isolated = true
	// Two images of nginx come with certbot.
	for _, inst := range collector.Instances(in, "nginx", "openresty") {
		for _, f := range in.Known {
			c, ok := f.(fact.Container)
			if !ok || c.ID != inst.Ref.ID {
				continue
			}
			r.room = maxOfOne
			switch {
			case strings.Contains(c.Image, "nginx-proxy-manager"):
				r.certbot(inst.FS, "/etc/letsencrypt/live")
			case strings.Contains(c.Image, "/swag"):
				r.certbot(inst.FS, "/config/etc/letsencrypt/live")
			}
		}
	}
	r.caddy(in, users, usersErr == nil)
	r.isolated = false
	for _, u := range users {
		// Not those of services, which are many.
		if uid, err := strconv.Atoi(u.UID); err == nil && uid >= 1000 && uid < 65534 {
			r.room = maxOfOne
			r.acme(in.Host, u)
		}
	}
	if ctx.Err() != nil {
		return r.res, ctx.Err()
	}
	if r.denied {
		r.warn("permission_denied", "the certificates of certbot are only readable by root; run with --sudo")
	}
	if r.sealed {
		r.res.Diagnostics = append(r.res.Diagnostics, collector.Diagnostic{
			Level: collector.LevelInfo, Code: "permission_denied", Message: "the certificates of Caddy are only readable by its user; run with --sudo",
		})
	}
	if r.private {
		r.res.Diagnostics = append(r.res.Diagnostics, collector.Diagnostic{
			Level: collector.LevelInfo, Code: "permission_denied", Message: "whether acme.sh has certificates in the homes that are not readable is not known; run with --sudo",
		})
	}
	if r.bad > 0 {
		r.warn("parse_error", fmt.Sprintf("%d certificates could not be read", r.bad))
	}
	if r.unknown {
		r.warn("unresolved_value", "the certificates of some Caddy could not be looked for")
	}
	if r.full {
		r.warn("parse_error", "there are too many certificates, some were not read")
	}
	if len(r.res.Facts)+len(r.res.Diagnostics) == 0 {
		return r.res, collector.ErrAbsent
	}
	return r.res, nil
}

type reader struct {
	ctx      context.Context
	res      collector.Result
	left     int  // reads, for the sources of one kind
	room     int  // the same, for one source
	full     bool // some were not read
	unknown  bool // Caddy, whose files cannot be listed
	isolated bool // see fact.Certificate
	bad      int
	denied   bool // those of certbot
	private  bool // some home, which may have some
	sealed   bool // those of Caddy
}

func (r *reader) warn(code, message string) {
	r.res.Diagnostics = append(r.res.Diagnostics, collector.Diagnostic{Level: collector.LevelWarning, Code: code, Message: message})
}

// spend counts a round trip, and tells whether there is room for it.
func (r *reader) spend() bool {
	if r.left <= 0 || r.room <= 0 {
		r.full = true
		return false
	}
	r.left--
	r.room--
	return r.ctx.Err() == nil
}

func (r *reader) certbot(files host.FS, dir string) {
	names, err := files.Glob(r.ctx, dir+"/*")
	if errors.Is(err, fs.ErrPermission) {
		r.denied = true
	}
	for _, name := range names {
		if path.Base(name) != "README" {
			r.read(files, name+"/cert.pem", "certbot", "")
		}
	}
}

// caddy reads what Caddy obtained by itself. Its users write there, so what comes
// from an ordinary one is marked as such.
//
// ponytail: a custom storage, or XDG_DATA_HOME on the machine, is missed.
func (r *reader) caddy(in collector.Input, users []collector.User, usersKnown bool) {
	owners, containers := map[int]string{}, map[string]fact.Container{}
	for _, f := range in.Known {
		switch f := f.(type) {
		case fact.Process:
			owners[f.PID] = f.User
		case fact.Container:
			containers[f.ID] = f
		}
	}
	done := map[string]bool{} // several instances can share a home
	for _, inst := range collector.Instances(in, "caddy", "frankenphp") {
		if inst.Ref.Kind == fact.RefContainer {
			r.room = maxOfOne
			if c, ok := containers[inst.Ref.ID]; ok {
				if !r.storage(inst.FS, "/data/caddy", c.User) {
					r.storage(inst.FS, "/root/.local/share/caddy", c.User)
				}
			}
			continue
		}
		r.unknown = r.unknown || !usersKnown
		for _, u := range users {
			if name := owners[inst.PID]; name != u.Name && name != u.UID || done[u.Home] {
				continue
			}
			done[u.Home] = true
			owner := ""
			if uid, err := strconv.Atoi(u.UID); err != nil || uid >= 1000 {
				owner = u.Name
			}
			r.room, r.isolated = maxOfOne, u.UID != "0"
			r.storage(in.Host, path.Join(u.Home, ".local/share/caddy"), owner)
		}
	}
}

// storage reads certificates/AUTHORITY/DOMAIN/DOMAIN.crt, where the star of a
// wildcard is "wildcard_". It returns false when there is no such directory.
func (r *reader) storage(files host.FS, dir, owner string) bool {
	authorities, err := files.Glob(r.ctx, dir+"/certificates/*")
	if err != nil {
		denied, missing := errors.Is(err, fs.ErrPermission), errors.Is(err, fs.ErrNotExist)
		r.sealed = r.sealed || denied
		r.unknown = r.unknown || !denied && !missing
		return !missing
	}
	before := len(r.res.Facts)
	for _, authority := range authorities {
		if !r.spend() {
			break
		}
		names, err := files.Glob(r.ctx, authority+"/*")
		r.sealed = r.sealed || errors.Is(err, fs.ErrPermission)
		for _, name := range names {
			base := path.Base(name)
			if looksLikeDomain.MatchString(strings.Replace(base, "wildcard_", "*", 1)) {
				r.read(files, name+"/"+base+".crt", "caddy", owner)
			}
		}
	}
	r.doubt(before)
	return true
}

// doubt clears the dates of certificates when a wildcard of the same Caddy is valid
// for longer. Since version 2.10, Caddy uses the wildcard, and no longer renews the
// other; before, it used the exact name. Either date could be wrong.
func (r *reader) doubt(from int) {
	until := map[string]time.Time{} // by wildcard
	for _, f := range r.res.Facts[from:] {
		c := f.(fact.Certificate)
		for _, name := range c.Names {
			if strings.HasPrefix(name, "*.") && c.NotAfter.After(until[name]) {
				until[name] = c.NotAfter
			}
		}
	}
	for i, f := range r.res.Facts[from:] {
		c := f.(fact.Certificate)
		if slices.ContainsFunc(c.Names, func(name string) bool {
			_, parent, _ := strings.Cut(name, ".")
			return until["*."+parent].After(c.NotAfter)
		}) {
			c.NotBefore, c.NotAfter = time.Time{}, time.Time{}
			r.res.Facts[from+i] = c
		}
	}
}

// acme reads the directories "example.com" and "example.com_ecc" of one user. There
// are others, for its scripts and accounts.
func (r *reader) acme(files host.FS, u collector.User) {
	dir, owner := path.Join(u.Home, ".acme.sh"), u.Name
	if u.UID == "0" {
		owner = ""
	}
	names, err := files.Glob(r.ctx, dir+"/*")
	if errors.Is(err, fs.ErrPermission) {
		r.private = true
	}
	if err != nil {
		return // most have none
	}
	for _, name := range names {
		if domain := strings.TrimSuffix(path.Base(name), "_ecc"); looksLikeDomain.MatchString(domain) {
			r.read(files, name+"/"+domain+".cer", "acme.sh", owner)
		}
	}
}

var (
	looksLikeDomain = regexp.MustCompile(`^(\*\.)?[\w-]+(\.[\w-]+)*\.[A-Za-z][\w-]+$`)
	notDomain       = regexp.MustCompile(`\.(sh|conf|env|csr|log|header)$`)
)

func (r *reader) read(files host.FS, name, tool, owner string) {
	if tool == "acme.sh" && notDomain.MatchString(path.Dir(name)) {
		return
	}
	if !r.spend() {
		return
	}
	data, err := files.ReadFile(r.ctx, name)
	if errors.Is(err, fs.ErrNotExist) && tool != "certbot" {
		return // asked for, but never obtained
	}
	c, ok := parse(data)
	if err != nil || !ok {
		r.bad++
		return
	}
	c.Tool, c.User, c.Isolated = tool, owner, r.isolated && owner == ""
	r.res.Facts = append(r.res.Facts, c)
}

// parse reads the first certificate, that of the site.
func parse(data []byte) (c fact.Certificate, ok bool) {
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		return c, false
	}
	parsed, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return c, false
	}
	for _, name := range parsed.DNSNames[:min(len(parsed.DNSNames), 100)] {
		if looksLikeDomain.MatchString(name) {
			c.Names = append(c.Names, strings.ToLower(name))
		}
	}
	c.NotBefore, c.NotAfter = parsed.NotBefore.UTC(), parsed.NotAfter.UTC()
	return c, len(c.Names) > 0
}
