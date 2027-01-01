package collector

import (
	"strings"

	"github.com/ArthurTab/boxray/internal/fact"
)

// Named describes the units and containers that run a known tool, going by names only.
// unit and image return the tool for the name of a unit, and for the last part of that
// of an image, or "".
func Named(in Input, detail fact.DetailName, unit, image func(string) string) (facts []fact.Fact) {
	add := func(kind fact.RefKind, id, tool string) {
		facts = append(facts, fact.Detail{At: fact.Ref{Kind: kind, ID: id}, Name: detail, Values: []string{tool}})
	}
	for _, f := range in.Known {
		switch f := f.(type) {
		case fact.Unit:
			// A timer that is not started does nothing, and neither does its service.
			timer := strings.HasSuffix(f.Name, ".timer")
			if f.State != "running" && (!timer || f.State != "waiting") {
				continue
			}
			tool := unit(f.Name)
			for _, t := range f.Triggers {
				if tool == "" {
					tool = unit(t)
				}
			}
			if tool != "" {
				add(fact.RefUnit, f.Name, tool)
			}
		case fact.Container:
			name, _, _ := strings.Cut(f.Image, "@")
			name, _, _ = strings.Cut(name[strings.LastIndexByte(name, '/')+1:], ":")
			if tool := image(name); tool != "" && f.State == "running" {
				add(fact.RefContainer, f.ID, tool)
			}
		}
	}
	return facts
}
