package backup

import (
	"slices"
	"strings"

	"github.com/ArthurTab/boxray/internal/check"
)

// Checks implements collector.Checker.
func (Collector) Checks() []check.Check {
	return []check.Check{{
		Code: "no_backup_seen", Level: check.Info, Absence: true, Needs: []string{"cron", "docker", "podman", "systemd"},
		Message: "This machine has databases, and boxray sees nothing that makes backups of them.",
		Fix:     "Schedule a backup to another machine. If a script, the host of this machine or another one does it already, all is well.",
		Machine: func(m *check.Machine) bool { return m.Any(hasData) && !m.Any(mayBackUp) },
	}}
}

// hasData tells whether a node keeps data that cannot be made again, unlike a cache.
func hasData(n check.Node) bool {
	return n.State == "running" && slices.ContainsFunc(strings.Split(n.Attributes["datastore"], ","), func(engine string) bool {
		return slices.Contains([]string{
			"arangodb", "cassandra", "clickhouse", "cockroachdb", "couchdb", "ferretdb", "influxdb", "mariadb", "mongodb",
			"mssql", "mysql", "neo4j", "postgres", "rethinkdb", "surrealdb",
		}, engine)
	})
}

// mayBackUp also believes names, and platforms, which can have backups of their own.
func mayBackUp(n check.Node) bool {
	name := strings.ToLower(n.Name)
	for _, other := range []string{"dpkg-db-backup", "coredump", "kdump"} { // the list of packages of Debian, and crashes
		if strings.Contains(name, other) {
			return false
		}
	}
	if n.Kind == "unit" && (n.State == "dead" || n.State == "failed") { // its timer counts instead
		return false
	}
	return n.Attributes["backup"] != "" || n.Attributes["managed_by"] != "" && n.Kind == "container" ||
		strings.Contains(name, "backup") || strings.Contains(name, "dump") || strings.Contains(name, "snapshot")
}
