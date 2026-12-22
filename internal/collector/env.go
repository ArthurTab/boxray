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
	"smtp": {"smtp", 25}, "smtps": {"smtp", 465}, "submission": {"smtp", 587}, "submissions": {"smtp", 465}, "ldap": {"ldap", 389}, "ldaps": {"ldap", 636},
}

// wellKnown tells the protocol of a port that nothing else is likely to use, for
// DB_HOST and DB_PORT.
var wellKnown = map[uint16]string{5432: "postgres", 3306: "mysql", 6379: "redis", 27017: "mongodb", 5672: "amqp", 1433: "sqlserver"}

var web = map[string]service{"http": {"http", 80}, "ws": {"http", 80}, "https": {"http", 443}, "wss": {"http", 443}}

var (
	// A name is as untrusted as a value: someone can have written the URL in its
	// place.
	variableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)
	hostVariable = regexp.MustCompile(`^(?:(.+_)(?:HOST|HOSTNAME|ADDR)|((?:.+_)?(?:DB|PG))HOST)$`)
	// Names for the program itself or its clients, not for what it depends on.
	inbound = regexp.MustCompile(`CORS|ORIGIN|FRONTEND|REDIRECT|CALLBACK|(CLIENT|PUBLIC|ROOT|SITE|EXTERNAL|NEXTAUTH)_?URL|^(APP|BASE)_URL$|^VIRTUAL_HOST$|^LETSENCRYPT_HOST$`)
)

// maxVariables limits those of one program, whose owner may be hostile.
const (
	maxVariables    = 1000
	maxVariable     = 2048 // bytes, as in host.ContainerInspectFormat
	maxAddresses    = 32   // in one URL
	maxDependencies = 1000
)

// HoldsAddress tells whether Dependencies looks at a "name=value" entry. For
// containers, host.ContainerInspectFormat applies the same rule on the target.
func HoldsAddress(entry string) bool {
	name, value, _ := strings.Cut(entry, "=")
	if strings.Contains(value, "://") {
		return true
	}
	switch name = strings.ToUpper(name); name[strings.LastIndexByte(name, '_')+1:] {
	case "HOST", "HOSTNAME", "ADDR", "PORT", "PGHOST", "PGPORT", "DBHOST", "DBPORT":
		return true
	}
	return false
}

// Dependencies finds what environment variables point to: URLs, and pairs such as
// DB_HOST and DB_PORT. Of a value, only the host, the port and the protocol are
// kept. The last of several variables with one name wins.
func Dependencies(from fact.Ref, vantage string, env []string) (facts []fact.Fact) {
	vars, ports := map[string]string{}, map[string]uint16{}
	for _, entry := range env {
		if len(vars) >= maxVariables {
			break
		}
		if len(entry) >= maxVariable || !HoldsAddress(entry) {
			continue
		}
		if name, value, ok := strings.Cut(entry, "="); ok && variableName.MatchString(name) && !inbound.MatchString(strings.ToUpper(name)) {
			vars[name] = strings.TrimSpace(value)
		}
	}
	names := slices.Sorted(maps.Keys(vars))
	for _, name := range names {
		if n, err := strconv.ParseUint(vars[name], 10, 16); err == nil {
			ports[strings.ToUpper(name)] = uint16(n)
		}
	}
	for _, name := range names {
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
			if found.protocol == "smtp" {
				found.port = 0 // 25, 465 or 587
			}
			if port := ports[m[1]+m[2]+"PORT"]; port != 0 {
				found.port = port
			}
			addresses = []string{value}
		}
		for _, address := range addresses[:min(len(addresses), maxAddresses)] {
			if len(facts) >= maxDependencies {
				return facts
			}
			// A Proxy without an instance only serves to parse.
			to, ok := new(Proxy).Upstream(address, found.port)
			if !ok && found.port == 0 && !strings.Contains(value, "://") {
				to, ok = new(Proxy).Upstream(address, 1)
				to.Port = 0 // the graph can still recognise a database by its name
			}
			if ip, err := netip.ParseAddr(to.Host); !ok || to.Socket != "" || address == "" || address[0] == ':' || err == nil && ip.IsUnspecified() {
				continue
			}
			to.Vantage = vantage
			protocol := found.protocol
			if protocol == "" {
				protocol = wellKnown[to.Port]
			}
			facts = append(facts, fact.Dependency{From: from, To: to, Protocol: protocol, Via: name})
		}
	}
	return facts
}

// parseURL reads "jdbc:postgresql+driver://user:password@host:port,host/path". The
// protocol is empty for a scheme that is not known.
func parseURL(s string) (found service, addresses []string) {
	scheme, _, _ := strings.Cut(s, "://")
	authority, ok := Authority(s)
	if !ok || strings.ContainsAny(authority, "()=") { // a list of properties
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
