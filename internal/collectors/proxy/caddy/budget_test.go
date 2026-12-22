package caddy

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ArthurTab/boxray/internal/collector/proxy"
)

// Any user can write such a file, and the time of all instances is counted together.
func TestHostileSize(t *testing.T) {
	var hosts, ranges, servers []string
	for i := range 300 {
		hosts = append(hosts, fmt.Sprintf(`"h%d.example.com"`, i))
	}
	for i := range 15 {
		ranges = append(ranges, fmt.Sprintf(`"10.%d.0.0/16"`, i))
	}
	handlers := strings.Repeat(`{"handler":"x"},`, 2500)
	for i := range 40 {
		servers = append(servers, fmt.Sprintf(`"s%d":{"routes":[{"match":[{"host":[%s],"remote_ip":{"ranges":[%s]}}],"handle":[%s{"handler":"x"}]}]}`,
			i, strings.Join(hosts, ","), strings.Join(ranges, ","), handlers))
	}
	start := time.Now()
	_ = parse([]byte(`{"apps":{"http":{"servers":{`+strings.Join(servers, ",")+`}}}}`), &proxy.Proxy{})
	if d := time.Since(start); d > 20*time.Second {
		t.Errorf("took %v", d)
	}
	t.Log(time.Since(start))
}
