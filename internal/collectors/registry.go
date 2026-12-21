// Package collectors lists the collectors compiled into boxray.
package collectors

import "github.com/ArthurTab/boxray/internal/collector"

// All returns every collector. Order has no effect on the result.
func All() []collector.Collector {
	return []collector.Collector{}
}
