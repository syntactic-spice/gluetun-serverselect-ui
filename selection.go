package main

import (
	"slices"
	"strings"

	"serverselect/internal/catalog"
	"serverselect/internal/vpn"
)

type choices map[string]bool

func options(values []string) choices {
	if len(values) == 0 {
		return nil
	}
	set := make(choices, len(values))
	for _, v := range values {
		set[strings.ToLower(v)] = true
	}
	return set
}

func (set choices) accepts(value string) bool {
	return len(set) == 0 || set[strings.ToLower(value)]
}

type filterIndex struct {
	hosts, names, countries, regions, cities, isps, categories choices
	numbers                                                    map[uint16]bool
}

func indexFilters(f vpn.Filters) filterIndex {
	index := filterIndex{
		hosts: options(f.Hostnames), names: options(f.Names), countries: options(f.Countries),
		regions: options(f.Regions), cities: options(f.Cities), isps: options(f.ISPs), categories: options(f.Categories),
		numbers: make(map[uint16]bool, len(f.Numbers)),
	}
	for _, n := range f.Numbers {
		index.numbers[n] = true
	}
	return index
}

// Compile large lists once, especially when Gluetun has many allowed hostnames.
// Alternatives within a field are ORed, fields are ANDed.
func matcher(f vpn.Filters) func(catalog.Server) bool {
	index := indexFilters(f)
	return func(s catalog.Server) bool {
		if (s.Dedicated && len(index.categories) == 0 && len(index.hosts) == 0) ||
			(f.FreeOnly && !s.Free) || (f.OwnedOnly && !s.Owned) || (f.StreamOnly && !s.Stream) ||
			(f.PremiumOnly && !s.Premium) || (f.PortForwardOnly && !s.PortForward) ||
			(f.MultiHopOnly && !s.MultiHop) || (f.SecureCoreOnly && !s.SecureCore) || (f.TorOnly && !s.Tor) {
			return false
		}
		return index.hosts.accepts(s.Hostname) && index.names.accepts(s.Name) && (len(index.numbers) == 0 || index.numbers[s.Number]) &&
			index.countries.accepts(s.Country) && index.regions.accepts(s.Region) && index.cities.accepts(s.City) && index.isps.accepts(s.ISP) &&
			(len(index.categories) == 0 || slices.ContainsFunc(s.Categories, index.categories.accepts))
	}
}

// Check every alternative, including values that didn't determine the chosen
// row. An otherwise valid switch must not forward arbitrary settings.
func knownFilters(rows []catalog.Server, f vpn.Filters) bool {
	index := indexFilters(f)
	remaining := func() int {
		return len(index.hosts) + len(index.names) + len(index.countries) + len(index.regions) + len(index.cities) + len(index.isps) + len(index.categories) + len(index.numbers)
	}
	for _, s := range rows {
		if remaining() == 0 {
			return true
		}
		index.hosts.discard(s.Hostname)
		index.names.discard(s.Name)
		index.countries.discard(s.Country)
		index.regions.discard(s.Region)
		index.cities.discard(s.City)
		index.isps.discard(s.ISP)
		for _, c := range s.Categories {
			index.categories.discard(c)
		}
		if s.Number != 0 {
			delete(index.numbers, s.Number)
		}
	}
	return remaining() == 0
}

func (set choices) discard(value string) {
	if len(set) > 0 && value != "" {
		delete(set, strings.ToLower(value))
	}
}

func uniqueMatch(rows []catalog.Server, f vpn.Filters) (catalog.Server, bool) {
	var found catalog.Server
	matches := matcher(f)
	for _, s := range rows {
		if !matches(s) {
			continue
		}
		if found.ID != "" {
			return catalog.Server{}, false
		}
		found = s
	}
	return found, found.ID != ""
}

// Narrow editable defaults just enough to select the requested catalog row.
// Some providers share hostnames, others expose only cities.
func selectionFor(rows []catalog.Server, s catalog.Server, f vpn.Filters) (vpn.Filters, bool) {
	if !matcher(f)(s) || !knownFilters(rows, f) {
		return vpn.Filters{}, false
	}
	if s.Hostname != "" {
		f.Hostnames = []string{s.Hostname}
	} else if s.City != "" {
		f.Cities = []string{s.City}
	} else {
		return vpn.Filters{}, false
	}
	if _, ok := uniqueMatch(rows, f); ok {
		return f, true
	}
	if s.Name != "" {
		f.Names = []string{s.Name}
	}
	if s.Number != 0 {
		f.Numbers = []uint16{s.Number}
	}
	if _, ok := uniqueMatch(rows, f); ok {
		return f, true
	}
	if s.City != "" {
		f.Cities = []string{s.City}
	}
	if s.Region != "" {
		f.Regions = []string{s.Region}
	}
	if s.Country != "" {
		f.Countries = []string{s.Country}
	}
	_, ok := uniqueMatch(rows, f)
	return f, ok
}

// Random leaves the choice to Gluetun. Search and tab selections are local,
// so translate a narrower subset to catalog selectors only when necessary.
// Verify the resulting filters exactly describe that subset before applying.
func randomFilters(rows []catalog.Server, f vpn.Filters, ids []string) (vpn.Filters, bool) {
	if !knownFilters(rows, f) {
		return vpn.Filters{}, false
	}
	match := matcher(f)
	if ids == nil {
		return f, slices.ContainsFunc(rows, match)
	}
	wanted := make(map[string]bool, len(ids))
	for _, id := range ids {
		wanted[id] = true
	}
	var subset []catalog.Server
	count := 0
	for _, s := range rows {
		if !match(s) {
			continue
		}
		count++
		if wanted[s.ID] {
			subset = append(subset, s)
		}
	}
	if len(subset) == 0 || len(subset) != len(wanted) {
		return vpn.Filters{}, false
	}
	if len(subset) == count {
		return f, true
	}
	for _, field := range []struct {
		values *[]string
		get    func(catalog.Server) string
	}{
		{&f.Hostnames, func(s catalog.Server) string { return s.Hostname }},
		{&f.Names, func(s catalog.Server) string { return s.Name }},
		{&f.Cities, func(s catalog.Server) string { return s.City }},
	} {
		var values []string
		seen := map[string]bool{}
		for _, s := range subset {
			v := field.get(s)
			if v == "" {
				values = nil
				break
			}
			if !seen[v] {
				values = append(values, v)
				seen[v] = true
			}
		}
		if len(values) == 0 {
			continue
		}
		*field.values = values
		matches := matcher(f)
		if !slices.ContainsFunc(rows, func(s catalog.Server) bool { return !wanted[s.ID] && matches(s) }) {
			return f, true
		}
	}
	return vpn.Filters{}, false
}
