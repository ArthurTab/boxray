// Package backup finds the timers and containers that make backups. The jobs of cron
// are found by its own collector.
package backup

import (
	"context"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
)

// images maps the last part of the name of an image to its tool.
var images = map[string]string{
	"borgmatic": "borgmatic", "docker-volume-backup": "docker-volume-backup", "volume-backup": "docker-volume-backup",
	"duplicati": "duplicati", "kopia": "kopia", "restic": "restic", "resticprofile": "resticprofile", "autorestic": "autorestic",
	"backrest": "backrest", "restic-backup-docker": "restic",
	"mysql-backup": "mysqldump", "postgres-backup-local": "pg_dump", "postgres-backup-s3": "pg_dump", "db-backup": "db-backup", "databasus": "databasus",
}

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "backup", Summary: "Timers, services and containers that make backups", Phase: collector.Service}
}

// Collect goes by names only. The configuration of these tools has the passwords
// that protect the backups.
func (Collector) Collect(_ context.Context, in collector.Input) (collector.Result, error) {
	var res collector.Result
	add := func(kind fact.RefKind, id, tool string) {
		res.Facts = append(res.Facts, fact.Detail{At: fact.Ref{Kind: kind, ID: id}, Name: fact.Backup, Values: []string{tool}})
	}
	for _, f := range in.Known {
		switch f := f.(type) {
		case fact.Unit:
			// A timer that is not started does nothing, and neither does its service.
			timer := strings.HasSuffix(f.Name, ".timer")
			if f.State != "running" && (!timer || f.State != "waiting") {
				continue
			}
			tool := collector.BackupName(f.Name)
			for _, t := range f.Triggers {
				if tool == "" {
					tool = collector.BackupName(t)
				}
			}
			if tool != "" {
				add(fact.RefUnit, f.Name, tool)
			}
		case fact.Container:
			image, _, _ := strings.Cut(f.Image, "@")
			image, _, _ = strings.Cut(image[strings.LastIndexByte(image, '/')+1:], ":")
			if tool := images[image]; tool != "" && f.State == "running" {
				add(fact.RefContainer, f.ID, tool)
			}
		}
	}
	if len(res.Facts) == 0 {
		return res, collector.ErrAbsent
	}
	return res, nil
}
