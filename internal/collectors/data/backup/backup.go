// Package backup finds the timers and containers that make backups. The jobs of cron
// are found by its own collector.
package backup

import (
	"context"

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
	res := collector.Result{Facts: collector.Named(in, fact.Backup, collector.BackupName, func(image string) string { return images[image] })}
	if len(res.Facts) == 0 {
		return res, collector.ErrAbsent
	}
	return res, nil
}
