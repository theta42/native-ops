package config

import (
	"fmt"
	"net/netip"
	"regexp"
	"sort"
	"strings"
)

// A site is a failure boundary: a set of hosts that can run, deploy and serve without reaching any
// other site (docs/sites.md). It is deliberately not a region, a provider or a data centre — a site may
// be one rack, one VPS, or one machine under a desk — so nothing here may depend on a provider.
//
// Phase 0: `sites:` and `hosts.<name>.site` are declared and validated, and nothing in plan or apply
// reads them yet. They are the label a later phase resolves ingress against and a bring-up places a
// workload on, so getting the shape and the refusals right now is the point.

// siteNameRe is the shape of a site's name: lowercase, no spaces, usable as a map key and in a log line.
var siteNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// SiteNames is sites:'s names, sorted.
func (f *FleetConfig) SiteNames() []string {
	out := make([]string, 0, len(f.Sites))
	for name := range f.Sites {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// SiteOf is the site a host belongs to, or "" when it names none (a fleet that declares no sites).
func (f *FleetConfig) SiteOf(host string) string {
	return f.Hosts[host].Site
}

// HostsInSite is the hosts of one site, sorted. Empty when no host names it.
func (f *FleetConfig) HostsInSite(site string) []string {
	var out []string
	for _, name := range f.HostNames() {
		if f.Hosts[name].Site == site {
			out = append(out, name)
		}
	}
	return out
}

// ValidateSites checks fleet.yml's `sites:` and `hosts.<name>.site`:
//
//   - a site's name is lowercase letters, digits and dashes, and each name is declared once (a map);
//   - declaring `sites:` requires every host to name one, and naming one requires it to be declared:
//     a host that silently belongs to no site cannot be placed or failed over, so that is refused
//     rather than defaulted;
//   - `mesh_cidr`, when set, is an IPv4 block that overlaps neither another site's nor any host's
//     bridge subnet (instance addresses could not be routed to it).
//
// A fleet with no `sites:` is unchanged: hosts may not name a site, and nothing else is checked.
func (f *FleetConfig) ValidateSites() error {
	names := f.SiteNames()
	for _, name := range names {
		if !siteNameRe.MatchString(name) {
			return fmt.Errorf("sites: %q is not a site name (lowercase letters, digits and dashes, starting with a letter or digit)", name)
		}
	}

	for _, host := range f.HostNames() {
		site := strings.TrimSpace(f.Hosts[host].Site)
		switch {
		case site == "" && len(names) > 0:
			return fmt.Errorf("hosts.%s has no site: fleet.yml declares %d site(s) (%s), and every host must belong to one; set hosts.%s.site", host, len(names), strings.Join(names, ", "), host)
		case site != "" && len(names) == 0:
			return fmt.Errorf("hosts.%s.site %q names no site: fleet.yml has no sites: block; declare it there, or remove the field", host, site)
		case site != "":
			if _, ok := f.Sites[site]; !ok {
				return fmt.Errorf("hosts.%s.site %q is not an entry of sites: (%s)", host, site, listOrNone(names))
			}
		}
	}

	// Each site's mesh_cidr, and no overlap with another site's or with a host's bridge subnet.
	type block struct {
		what string
		p    netip.Prefix
	}
	var seen []block
	for _, name := range names {
		raw := strings.TrimSpace(f.Sites[name].MeshCIDR)
		if raw == "" {
			continue
		}
		p, err := netip.ParsePrefix(raw)
		if err != nil || !p.Addr().Is4() {
			return fmt.Errorf("sites.%s.mesh_cidr %q is not an IPv4 CIDR (for example 10.99.1.0/24)", name, raw)
		}
		if p.Bits() > 30 {
			return fmt.Errorf("sites.%s.mesh_cidr %q is too small (at most /30)", name, raw)
		}
		p = p.Masked()
		for _, s := range seen {
			if s.p.Overlaps(p) {
				return fmt.Errorf("sites.%s.mesh_cidr %s overlaps %s %s", name, p, s.what, s.p)
			}
		}
		seen = append(seen, block{what: "sites." + name + ".mesh_cidr", p: p})
	}

	if len(seen) == 0 {
		return nil
	}
	for _, host := range f.HostNames() {
		subnet, err := f.HostNetwork(host).Subnet()
		if err != nil {
			continue // a bridge CIDR that does not parse is left to the plan, as in ValidateHostNetworks
		}
		for _, s := range seen {
			if s.p.Overlaps(subnet) {
				return fmt.Errorf("%s %s overlaps host %s's bridge subnet %s; a site's mesh block must not be an instance network", s.what, s.p, host, subnet)
			}
		}
	}
	return nil
}
