package collector

import (
	"path"
	"slices"
	"strings"
)

// backupTools are programs that do nothing else than backups. rsync, rclone and tar
// are not among them.
var backupTools = []string{
	"autopostgresqlbackup", "automysqlbackup", "autorestic", "barman", "borg", "borgmatic", "btrbk", "duplicati", "duplicity",
	"kopia", "mariabackup", "mariadb-dump", "mongodump", "mydumper", "mysqldump", "pg_basebackup", "pg_dump", "pg_dumpall",
	"pgbackrest", "proxmox-backup-client", "rdiff-backup", "restic", "resticprofile", "rsnapshot", "sanoid", "syncoid",
	"tarsnap", "vzdump", "wal-g", "xtrabackup", "zfs-autobackup",
}

// BackupTool returns the name of a program if it makes backups, or "".
func BackupTool(program string) string {
	if name := path.Base(program); slices.Contains(backupTools, name) {
		return name
	}
	return ""
}

// BackupUnit finds a backup tool in the name of a systemd unit, such as
// "restic-backup.timer" or "pgbackrest@main.service".
func BackupUnit(unit string) string {
	name := strings.TrimSuffix(unit, path.Ext(unit))
	if tool := BackupTool(name); tool != "" {
		return tool
	}
	for word := range strings.FieldsFuncSeq(name, func(r rune) bool { return strings.ContainsRune("-@._", r) }) {
		if tool := BackupTool(word); tool != "" {
			return tool
		}
	}
	return ""
}
