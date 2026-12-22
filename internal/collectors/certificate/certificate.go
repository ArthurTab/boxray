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
	"strconv"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
	"github.com/ArthurTab/boxray/internal/host"
)

// maxFiles limits what is read: each certificate takes a round trip.
const maxFiles = 200

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "certificate", Summary: "Certificates of certbot and acme.sh, and when they expire", Phase: collector.Service}
}

// Collect reads certificates, which are public, and never the keys next to them.
//
// ponytail: Caddy and Traefik renew theirs on their own, and are not read.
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
	if errors.Is(err, fs.ErrNotExist) && tool == "acme.sh" {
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
	c.NotAfter = parsed.NotAfter.UTC()
	return c, len(c.Names) > 0
}
