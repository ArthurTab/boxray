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

// maxFiles limits what is read: each certificate takes a round trip.
const maxFiles = 200

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "certificate", Summary: "Certificates of certbot, acme.sh and Caddy, and when they expire", Phase: collector.Service}
}

// Collect reads certificates, which are public, and never the keys next to them.
//
// Traefik keeps both in one file, which is not read.
func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	r := reader{ctx: ctx, left: maxFiles}
	r.certbot(in.Host, "/etc/letsencrypt/live")
	// Two images of nginx come with certbot.
	for _, inst := range collector.Instances(in, "nginx", "openresty") {
		for _, f := range in.Known {
			c, ok := f.(fact.Container)
			if !ok || c.ID != inst.Ref.ID {
				continue
			}
			switch {
			case strings.Contains(c.Image, "nginx-proxy-manager"):
				r.certbot(inst.FS, "/etc/letsencrypt/live")
			case strings.Contains(c.Image, "/swag"):
				r.certbot(inst.FS, "/config/etc/letsencrypt/live")
			}
		}
	}
	users, err := collector.Users(ctx, in.Host)
	r.caddy(in, users)
	if err == nil {
		for _, u := range users {
			// Not those of services, which are many.
			if uid, err := strconv.Atoi(u.UID); err == nil && (uid == 0 || uid >= 1000 && uid < 65534) {
				r.acme(in.Host, u)
			}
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
	if r.left < 0 {
		r.warn("parse_error", "there are too many certificates, some were not read")
	}
	if len(r.res.Facts)+len(r.res.Diagnostics) == 0 {
		return r.res, collector.ErrAbsent
	}
	return r.res, nil
}

type reader struct {
	ctx     context.Context
	res     collector.Result
	left    int
	bad     int
	denied  bool // those of certbot
	private bool // some home, which may have some
	sealed  bool // those of Caddy
}

func (r *reader) warn(code, message string) {
	r.res.Diagnostics = append(r.res.Diagnostics, collector.Diagnostic{Level: collector.LevelWarning, Code: code, Message: message})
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
func (r *reader) caddy(in collector.Input, users []collector.User) {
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
			if c, ok := containers[inst.Ref.ID]; ok {
				if !r.storage(inst.FS, "/data/caddy", c.User) {
					r.storage(inst.FS, "/root/.local/share/caddy", c.User)
				}
			}
			continue
		}
		for _, u := range users {
			if name := owners[inst.PID]; name != u.Name && name != u.UID || done[u.Home] {
				continue
			}
			done[u.Home] = true
			owner := ""
			if uid, err := strconv.Atoi(u.UID); err != nil || uid >= 1000 {
				owner = u.Name
			}
			r.storage(in.Host, path.Join(u.Home, ".local/share/caddy"), owner)
		}
	}
}

// storage reads certificates/AUTHORITY/DOMAIN/DOMAIN.crt, where the star of a
// wildcard is "wildcard_". It returns false when there is no such directory.
func (r *reader) storage(files host.FS, dir, owner string) bool {
	authorities, err := files.Glob(r.ctx, dir+"/certificates/*")
	if err != nil {
		r.sealed = r.sealed || errors.Is(err, fs.ErrPermission)
		return !errors.Is(err, fs.ErrNotExist)
	}
	before := len(r.res.Facts)
	for _, authority := range authorities {
		names, err := files.Glob(r.ctx, authority+"/*")
		r.sealed = r.sealed || errors.Is(err, fs.ErrPermission)
		for _, name := range names {
			base := path.Base(name)
			if looksLikeDomain.MatchString(strings.Replace(base, "wildcard_", "*", 1)) {
				r.read(files, name+"/"+base+".crt", "caddy", owner)
			}
		}
	}
	r.dropReplaced(before)
	return true
}

// dropReplaced forgets certificates that a wildcard of the same Caddy, valid for
// longer, made useless. Caddy no longer renews them, and only deletes them some
// time after they expire.
func (r *reader) dropReplaced(from int) {
	until := map[string]time.Time{} // by wildcard
	for _, f := range r.res.Facts[from:] {
		c := f.(fact.Certificate)
		for _, name := range c.Names {
			if strings.HasPrefix(name, "*.") && c.NotAfter.After(until[name]) {
				until[name] = c.NotAfter
			}
		}
	}
	kept := slices.DeleteFunc(r.res.Facts[from:], func(f fact.Fact) bool {
		c := f.(fact.Certificate)
		return !slices.ContainsFunc(c.Names, func(name string) bool {
			_, parent, _ := strings.Cut(name, ".")
			return !until["*."+parent].After(c.NotAfter)
		})
	})
	r.res.Facts = r.res.Facts[:from+len(kept)]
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
	if r.left--; r.left < 0 || r.ctx.Err() != nil {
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
	c.Tool, c.User = tool, owner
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
