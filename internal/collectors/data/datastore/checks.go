package datastore

import (
	"slices"
	"strings"

	"github.com/ArthurTab/boxray/internal/check"
)

// ports are those of the engines that only programs next to them should reach. The
// others are often meant for a whole network: brokers, object stores and metrics.
// A program that has a database inside, such as GitLab, can have other open ports.
var ports = map[string][]uint16{
	"arangodb": {8529}, "beanstalkd": {11300}, "cassandra": {9042}, "chroma": {8000}, "clickhouse": {8123, 9000},
	"cockroachdb": {26257}, "couchdb": {5984}, "dragonfly": {6379}, "elasticsearch": {9200}, "etcd": {2379},
	"ferretdb": {27017}, "influxdb": {8086}, "kafka": {9092}, "keydb": {6379}, "mariadb": {3306}, "memcached": {11211},
	"milvus": {19530}, "mongodb": {27017}, "mssql": {1433}, "mysql": {3306}, "neo4j": {7474, 7687}, "opensearch": {9200},
	"postgres": {5432}, "pulsar": {6650}, "qdrant": {6333, 6334}, "redis": {6379}, "redpanda": {9092},
	"rethinkdb": {28015}, "scylladb": {9042}, "solr": {8983}, "surrealdb": {8000}, "valkey": {6379}, "weaviate": {8080},
	"zookeeper": {2181},
}

// Checks implements collector.Checker.
func (Collector) Checks() []check.Check {
	return []check.Check{{
		Code: "database_open", Level: check.Critical,
		Message: "is a database that listens on every address, and no known firewall rule stops other machines.",
		Fix:     "Make it listen on 127.0.0.1, or publish its port there if it is in a container. Containers of the same network need no published port.",
		Node: func(_ *check.Machine, n check.Node) bool {
			return slices.ContainsFunc(strings.Split(n.Attributes["datastore"], ","), func(engine string) bool {
				return len(ports[engine]) > 0 && check.HasOpen(n, ports[engine]...)
			})
		},
	}}
}
