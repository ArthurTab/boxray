package collector

import "testing"

func TestBackupName(t *testing.T) {
	for name, want := range map[string]string{
		"restic-backup.timer": "restic", "borgmatic.timer": "borgmatic", "pgbackrest@main.service": "pgbackrest",
		"wal-g.service": "wal-g", "restic-backup": "restic", "restic-backup.sh": "restic", "backup.sh": "",
		"dpkg-db-backup.timer": "", "app.service": "", "borgwarner.service": "",
	} {
		if got := BackupName(name); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
}
