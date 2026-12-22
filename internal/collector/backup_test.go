package collector

import "testing"

func TestBackupUnit(t *testing.T) {
	for unit, want := range map[string]string{
		"restic-backup.timer": "restic", "borgmatic.timer": "borgmatic", "pgbackrest@main.service": "pgbackrest",
		"wal-g.service": "wal-g", "dpkg-db-backup.timer": "", "app.service": "", "borgwarner.service": "",
	} {
		if got := BackupUnit(unit); got != want {
			t.Errorf("%s: got %q, want %q", unit, got, want)
		}
	}
}
