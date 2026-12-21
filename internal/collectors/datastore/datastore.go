// Package datastore identifies databases by the name of their program. It never
// connects to one.
package datastore

import (
	"context"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
)

// engines maps each engine to its programs. Linux cuts names after 15 bytes.
var engines = []struct {
	name     string
	programs []string
}{
	{"clickhouse", []string{"clickhouse-serv", "clickhouse"}},
	{"couchdb", []string{"couchdb"}},
	{"etcd", []string{"etcd"}},
	{"influxdb", []string{"influxd", "influxdb3"}},
	{"mariadb", []string{"mariadbd"}},
	{"memcached", []string{"memcached"}},
	{"mongodb", []string{"mongod", "mongos"}},
	{"mysql", []string{"mysqld"}}, // also MariaDB before 10.5
	{"postgres", []string{"postgres", "postmaster"}},
	{"redis", []string{"redis-server"}},
	{"valkey", []string{"valkey-server"}},
}

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "datastore", Summary: "Databases, identified by the name of their program", Phase: collector.Service}
}

func (Collector) Collect(_ context.Context, in collector.Input) (collector.Result, error) {
	var res collector.Result
	for _, e := range engines {
		for _, inst := range collector.Instances(in, e.programs...) {
			res.Facts = append(res.Facts, fact.Datastore{At: inst.Ref, Engine: e.name})
		}
	}
	if len(res.Facts) == 0 {
		return res, collector.ErrAbsent
	}
	return res, nil
}
