---
name: add-collector
description: Use when adding support for a new technology to boxray (reverse proxy, container runtime, service manager, datastore...) or extending an existing collector. Covers the package template, registration, fixtures and tests.
---

# Add a collector

A collector is one package in `internal/collectors/<family>/` and one line in the registry. If you need to edit anything else, stop and consult the `architect` agent.

Reference: `.agents/docs/collectors.md`.

## 1. Decide before coding

- **Is a collector needed?** A new database is usually one more entry in `datastore`, not a package.
- **Family:** the folder it goes in, among those that exist. See `.agents/docs/architecture.md`.
- **Phase:** `Base` if it describes the machine, `Service` if it inspects a program that is running.
- **Source**, best first: a read-only API, a command with machine-readable output, a config file.
- **Facts:** which existing types you will emit. A missing type goes to the `architect` agent.
- **Secrets:** what credentials this source can contain, and how you avoid reading them into a fact.

## 2. Write the package

Template for a service collector. It reads a made-up proxy whose config has one `domain upstream` pair per line.

```go
// Package exampled reads routes from the exampled reverse proxy.
package exampled

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"strconv"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
)

const configPath = "/etc/exampled/routes.conf"

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{
		Name:    "exampled",
		Summary: "Routes of the exampled reverse proxy",
		Phase:   collector.Service,
	}
}

func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	var res collector.Result

	instances := collector.Instances(in, "exampled")
	if len(instances) == 0 {
		return res, collector.ErrAbsent
	}

	for _, inst := range instances {
		data, err := inst.FS.ReadFile(ctx, configPath)
		if err != nil {
			code := "parse_error"
			if errors.Is(err, fs.ErrPermission) {
				code = "permission_denied"
			}
			res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{
				Level:   collector.LevelWarning,
				Code:    code,
				Message: "cannot read " + configPath,
			})
			continue
		}

		routes, badLines := parse(data)
		for _, r := range routes {
			r.upstream.Vantage = inst.Vantage // localhost depends on where the proxy runs
			res.Facts = append(res.Facts, fact.Route{
				By:        inst.Ref,
				Hosts:     []string{r.domain},
				Upstreams: []fact.Endpoint{r.upstream},
			})
		}
		for _, n := range badLines {
			// The line number only: the line itself could hold a secret.
			res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{
				Level:   collector.LevelWarning,
				Code:    "parse_error",
				Message: fmt.Sprintf("%s:%d: not a route", configPath, n),
			})
		}
	}
	return res, nil
}

type route struct {
	domain   string
	upstream fact.Endpoint
}

// parse is kept free of I/O so that it can be tested and fuzzed on its own.
func parse(data []byte) (routes []route, badLines []int) {
	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			badLines = append(badLines, i+1)
			continue
		}
		host, portText, err := net.SplitHostPort(fields[1])
		if err != nil {
			badLines = append(badLines, i+1)
			continue
		}
		port, err := strconv.ParseUint(portText, 10, 16)
		if err != nil {
			badLines = append(badLines, i+1)
			continue
		}
		routes = append(routes, route{
			domain:   fields[0],
			upstream: fact.Endpoint{Host: host, Port: uint16(port)},
		})
	}
	return routes, badLines
}
```

A base collector has the same shape. It uses `in.Host.Run` with one bulk command instead of `Instances`, and returns `ErrAbsent` when the program is not installed.

## 3. Register it

Add `exampled.New(),` to `All()` in `internal/collectors/registry.go`, with those of its family.

A new command also needs an entry in `internal/host/policy.go`, followed by a `security-reviewer` pass.

## 4. Test it

Record fixtures with the `capture-fixture` skill. Cover the six cases in `.agents/docs/testing.md`, then:

```bash
go test ./internal/collectors/proxy/exampled
go test ./...
golangci-lint run
```

Add a test in `internal/graph` if the technology produces a combination of facts that no other collector does.

## 5. Finish

- Add a row to the table in `.agents/docs/collectors.md`.
- Try it on a real machine, both locally and with `--host`. The two results must match.
- Run the `collector-reviewer` agent.

## Common mistakes

- `Vantage` left empty for a container
- Reading only the default config path when the program was started with another one
- Assuming a single instance
- Returning `ErrAbsent` on a permission error
- One SSH command per container
- Quoting a config line in a diagnostic
