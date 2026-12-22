// Package datastore identifies databases by the name of their program, or of their
// image or unit when that says nothing. It never
// connects to one.
package datastore

import (
	"context"
	"slices"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
)

// engines maps each engine to its programs. Linux cuts names after 15 bytes.
// images and units are for those whose program has a generic name, such as java or
// beam.smp: the last part of the name of an image, and names of systemd units.
//
// TimescaleDB and the like are missing on purpose: their program is postgres.
//
// Brokers and object stores are here too: they keep the data of other programs.
var engines = []struct {
	name     string
	programs []string
	images   []string
	units    []string
}{
	{name: "activemq", images: []string{"activemq", "activemq-classic", "activemq-artemis"}, units: []string{"activemq"}},
	{name: "arangodb", programs: []string{"arangod"}},
	{name: "beanstalkd", programs: []string{"beanstalkd"}},
	{name: "cassandra", images: []string{"cassandra"}, units: []string{"cassandra"}},
	{name: "chroma", programs: []string{"chroma"}, images: []string{"chroma"}, units: []string{"chroma"}},
	{name: "clickhouse", programs: []string{"clickhouse-serv", "clickhouse"}},
	{name: "cockroachdb", programs: []string{"cockroach"}},
	{name: "couchdb", programs: []string{"couchdb"}, images: []string{"couchdb"}, units: []string{"couchdb"}},
	{name: "dragonfly", programs: []string{"dragonfly"}},
	{name: "elasticsearch", images: []string{"elasticsearch"}, units: []string{"elasticsearch"}},
	{name: "etcd", programs: []string{"etcd"}},
	{name: "ferretdb", programs: []string{"ferretdb"}},
	{name: "garage", programs: []string{"garage"}},
	{name: "influxdb", programs: []string{"influxd", "influxdb3"}},
	{name: "kafka", images: []string{"kafka", "kafka-native", "cp-kafka"}, units: []string{"kafka"}},
	{name: "keydb", programs: []string{"keydb-server"}},
	{name: "loki", programs: []string{"loki"}},
	{name: "mariadb", programs: []string{"mariadbd"}},
	{name: "meilisearch", programs: []string{"meilisearch"}},
	{name: "memcached", programs: []string{"memcached"}},
	{name: "milvus", programs: []string{"milvus"}},
	{name: "minio", programs: []string{"minio"}},
	{name: "mongodb", programs: []string{"mongod", "mongos"}},
	{name: "mosquitto", programs: []string{"mosquitto"}},
	{name: "mssql", programs: []string{"sqlservr"}},
	{name: "mysql", programs: []string{"mysqld"}}, // also MariaDB before 10.5
	{name: "nats", programs: []string{"nats-server"}},
	{name: "neo4j", images: []string{"neo4j"}, units: []string{"neo4j"}},
	{name: "opensearch", images: []string{"opensearch"}, units: []string{"opensearch"}},
	{name: "postgres", programs: []string{"postgres", "postmaster"}},
	{name: "prometheus", programs: []string{"prometheus"}},
	{name: "pulsar", images: []string{"pulsar", "pulsar-all"}, units: []string{"pulsar"}},
	{name: "qdrant", programs: []string{"qdrant"}},
	{name: "rabbitmq", images: []string{"rabbitmq"}, units: []string{"rabbitmq-server"}},
	{name: "redis", programs: []string{"redis-server"}},
	{name: "redpanda", programs: []string{"redpanda"}},
	{name: "rethinkdb", programs: []string{"rethinkdb"}},
	{name: "scylladb", programs: []string{"scylla"}},
	{name: "seaweedfs", programs: []string{"weed"}},
	{name: "solr", images: []string{"solr"}, units: []string{"solr"}},
	{name: "surrealdb", programs: []string{"surreal"}},
	{name: "typesense", programs: []string{"typesense-serve"}},
	{name: "valkey", programs: []string{"valkey-server"}},
	{name: "victoriametrics", programs: []string{"victoria-metric"}, images: []string{"victoria-metrics"}, units: []string{"victoriametrics", "victoria-metrics"}},
	{name: "weaviate", programs: []string{"weaviate"}},
	{name: "zookeeper", images: []string{"zookeeper"}, units: []string{"zookeeper"}},
}

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "datastore", Summary: "Databases, brokers and object stores, identified by name", Phase: collector.Service}
}

func (Collector) Collect(_ context.Context, in collector.Input) (collector.Result, error) {
	var res collector.Result
	for _, e := range engines {
		var found []fact.Ref
		for _, inst := range collector.Instances(in, e.programs...) {
			found = append(found, inst.Ref)
		}
		for _, f := range in.Known {
			switch f := f.(type) {
			case fact.Container:
				if f.PID != 0 && slices.Contains(e.images, imageName(f.Image)) {
					found = append(found, fact.Ref{Kind: fact.RefContainer, ID: f.ID})
				}
			case fact.Unit:
				if name, ok := strings.CutSuffix(f.Name, ".service"); ok && f.MainPID != 0 && slices.Contains(e.units, name) {
					found = append(found, fact.Ref{Kind: fact.RefUnit, ID: f.Name})
				}
			}
		}
		for i, ref := range found {
			if !slices.Contains(found[:i], ref) {
				res.Facts = append(res.Facts, fact.Datastore{At: ref, Engine: e.name})
			}
		}
	}
	if len(res.Facts) == 0 {
		return res, collector.ErrAbsent
	}
	return res, nil
}

// imageName returns "rabbitmq" for "registry:5000/library/rabbitmq:4@sha256:...".
func imageName(image string) string {
	image, _, _ = strings.Cut(image, "@")
	image = image[strings.LastIndexByte(image, '/')+1:]
	image, _, _ = strings.Cut(image, ":")
	return image
}
