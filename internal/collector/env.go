package collector

import (
	"maps"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/ArthurTab/boxray/internal/fact"
)

// service is what a scheme or a variable name says about the other side.
type service struct {
	protocol string
	port     uint16
}

// services lists what programs depend on. Its protocols are those that the graph
// accepts outside the machine.
var services = map[string]service{
	"postgres": {"postgres", 5432}, "postgresql": {"postgres", 5432}, "pg": {"postgres", 5432}, "pghost": {"postgres", 5432},
	"mysql": {"mysql", 3306}, "mysql2": {"mysql", 3306}, "mariadb": {"mysql", 3306},
	"redis": {"redis", 6379}, "rediss": {"redis", 6379}, "valkey": {"redis", 6379},
	"mongo": {"mongodb", 27017}, "mongodb": {"mongodb", 27017},
	"amqp": {"amqp", 5672}, "amqps": {"amqp", 5671}, "rabbitmq": {"amqp", 5672},
	"nats": {"nats", 4222}, "kafka": {"kafka", 9092}, "mqtt": {"mqtt", 1883}, "mqtts": {"mqtt", 8883},
	"memcached": {"memcached", 11211}, "clickhouse": {"clickhouse", 9000}, "sqlserver": {"sqlserver", 1433},
	"smtp": {"smtp", 25}, "smtps": {"smtp", 465}, "ldap": {"ldap", 389}, "ldaps": {"ldap", 636},
}

var web = map[string]service{"http": {"http", 80}, "ws": {"http", 80}, "https": {"http", 443}, "wss": {"http", 443}}

var (
	// A name is as untrusted as a value: someone can have written the URL in its
	// place.
	variableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)
	hostVariable = regexp.MustCompile(`^(.+_)(HOST|HOSTNAME|ADDR)$|^PG(HOST)$`)
	// Names for the clients of a program, not for what it depends on.
	inbound = regexp.MustCompile(`CORS|ORIGIN|^VIRTUAL_HOST$|^LETSENCRYPT_HOST$`)
)

// Dependencies finds what environment variables point to: URLs, and pairs such as
// DB_HOST and DB_PORT. Of a value, only the host, the port and the protocol are
// kept. The last of several variables with one name wins.
func Dependencies(from fact.Ref, vantage string, env []string) (facts []fact.Fact) {
	vars := map[string]string{}
	for _, entry := range env {
		if name, value, ok := strings.Cut(entry, "="); ok && variableName.MatchString(name) && !inbound.MatchString(strings.ToUpper(name)) {
			vars[name] = strings.TrimSpace(value)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(vars)) {
		value := vars[name]
		var found service
		var addresses []string
		if strings.Contains(value, "://") {
			found, addresses = parseURL(value)
		} else if m := hostVariable.FindStringSubmatch(strings.ToUpper(name)); m != nil {
			for segment := range strings.SplitSeq(strings.ToLower(name), "_") {
				if s, ok := services[segment]; ok {
					found = s
				}
			}
			portName := name[:len(m[1])] + "PORT"
			if m[3] != "" {
				portName = name[:2] + "PORT"
			}
			for other, port := range vars {
				if n, err := strconv.ParseUint(port, 10, 16); err == nil && strings.EqualFold(other, portName) {
					found.port = uint16(n)
				}
			}
			addresses = []string{value}
		}
		for _, address := range addresses {
			// A Proxy without an instance only serves to parse.
			to, ok := new(Proxy).Upstream(address, found.port)
			if ip, err := netip.ParseAddr(to.Host); !ok || address == "" || address[0] == ':' || err == nil && ip.IsUnspecified() {
				continue
			}
			to.Vantage = vantage
			facts = append(facts, fact.Dependency{From: from, To: to, Protocol: found.protocol, Via: name})
		}
	}
	return facts
}

// parseURL reads "jdbc:postgresql+driver://user:password@host:port,host/path". The
// protocol is empty for a scheme that is not known.
func parseURL(s string) (found service, addresses []string) {
	scheme, _, _ := strings.Cut(s, "://")
	authority, ok := Authority(s)
	if !ok {
		return service{}, nil
	}
	scheme = strings.TrimPrefix(strings.ToLower(scheme), "jdbc:")
	if strings.HasSuffix(scheme, "+srv") {
		return service{}, nil // a DNS record, not a host
	}
	scheme, _, _ = strings.Cut(scheme, "+")
	if found, ok = services[scheme]; ok {
		return found, strings.Split(authority, ",")
	}
	return web[scheme], []string{authority}
}

// Authority returns the "host:port" of a URL, without credentials. It refuses a
// URL with a "@" further on: when a password holds "/", "?" or "#", what looks
// like the host is the user and the start of that password.
func Authority(s string) (authority string, ok bool) {
	_, rest, ok := strings.Cut(s, "://")
	end := strings.IndexAny(rest, "/?#;")
	if end < 0 {
		end = len(rest)
	}
	if !ok || strings.Contains(rest[end:], "@") {
		return "", false
	}
	return rest[strings.LastIndexByte(rest[:end], '@')+1 : end], true
}
