package config

import (
	"strings"
	"testing"
)

// A fleet that declares sites must say which site every host is in, and every site's mesh block must be
// clear of instance networks. Phase 0: the label is validated, and nothing else about it is planned.
func TestSitesAreValidated(t *testing.T) {
	const fleet = `
name: f
default_host: h1
sites:
  va: { mesh_cidr: 10.99.1.0/24 }
  bhs: { mesh_cidr: 10.99.2.0/24 }
hosts:
  h1: { provider: static, address: 192.0.2.10, site: va }
  h2: { provider: static, address: 192.0.2.11, site: va, network: { ipv4_cidr: 10.0.101.0/24 } }
  h3: { provider: static, address: 192.0.2.12, site: bhs, network: { ipv4_cidr: 10.0.102.0/24 } }
`
	cfg, err := LoadFleetConfig(writeFleet(t, fleet))
	if err != nil {
		t.Fatalf("a fleet with two sites should load: %v", err)
	}
	if got := cfg.SiteOf("h3"); got != "bhs" {
		t.Fatalf("SiteOf(h3) = %q, want bhs", got)
	}
	if got := strings.Join(cfg.HostsInSite("va"), ","); got != "h1,h2" {
		t.Fatalf("HostsInSite(va) = %q, want h1,h2", got)
	}
	if got := strings.Join(cfg.SiteNames(), ","); got != "bhs,va" {
		t.Fatalf("SiteNames() = %q, want bhs,va", got)
	}

	cases := []struct {
		name string
		body string
		want string
	}{
		{
			name: "host names a site that is not declared",
			body: "name: f\nsites:\n  va: {}\nhosts:\n  h1: {provider: static, address: 192.0.2.10, site: bhs}\n",
			want: `hosts.h1.site "bhs" is not an entry of sites: (va)`,
		},
		{
			name: "a host belongs to no site while sites are declared",
			body: "name: f\nsites:\n  va: {}\nhosts:\n  h1: {provider: static, address: 192.0.2.10}\n",
			want: "hosts.h1 has no site",
		},
		{
			name: "a host names a site but no sites: block exists",
			body: "name: f\nhosts:\n  h1: {provider: static, address: 192.0.2.10, site: va}\n",
			want: "fleet.yml has no sites: block",
		},
		{
			name: "a site name is not a usable name",
			body: "name: f\nsites:\n  \"Virginia\": {}\nhosts:\n  h1: {provider: static, address: 192.0.2.10, site: Virginia}\n",
			want: `sites: "Virginia" is not a site name`,
		},
		{
			name: "a site's mesh block is not a CIDR",
			body: "name: f\nsites:\n  va: { mesh_cidr: 10.99.1.0/33 }\nhosts:\n  h1: {provider: static, address: 192.0.2.10, site: va}\n",
			want: "sites.va.mesh_cidr \"10.99.1.0/33\" is not an IPv4 CIDR",
		},
		{
			name: "two sites' mesh blocks overlap",
			body: "name: f\ndefault_host: h1\nsites:\n  va: { mesh_cidr: 10.99.0.0/16 }\n  bhs: { mesh_cidr: 10.99.1.0/24 }\nhosts:\n  h1: {provider: static, address: 192.0.2.10, site: va}\n  h2: {provider: static, address: 192.0.2.11, site: bhs, network: { ipv4_cidr: 10.0.101.0/24 }}\n",
			want: "overlaps sites.bhs.mesh_cidr",
		},
		{
			name: "a site's mesh block overlaps a host's instance network",
			body: "name: f\nsites:\n  va: { mesh_cidr: 10.0.100.0/24 }\nhosts:\n  h1: {provider: static, address: 192.0.2.10, site: va}\n",
			want: "overlaps host h1's bridge subnet",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := LoadFleetConfig(writeFleet(t, tc.body))
			if err == nil {
				t.Fatalf("expected an error containing %q, got none", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %q, want it to contain %q", err, tc.want)
			}
		})
	}
}

// A fleet without sites is unchanged: no host carries a site and nothing is refused.
func TestFleetWithoutSitesIsUnchanged(t *testing.T) {
	cfg, err := LoadFleetConfig(writeFleet(t, "name: f\nhosts:\n  h1: {provider: static, address: 192.0.2.10}\n"))
	if err != nil {
		t.Fatalf("a fleet without sites: %v", err)
	}
	if got := cfg.SiteOf("h1"); got != "" {
		t.Fatalf("SiteOf(h1) = %q, want empty", got)
	}
	if got := cfg.SiteNames(); len(got) != 0 {
		t.Fatalf("SiteNames() = %v, want none", got)
	}
}

// A site may omit mesh_cidr; it is the grouping, not the address block.
func TestSiteWithoutMeshCIDRLoads(t *testing.T) {
	cfg, err := LoadFleetConfig(writeFleet(t, "name: f\nsites:\n  va: {}\nhosts:\n  h1: {provider: static, address: 192.0.2.10, site: va}\n"))
	if err != nil {
		t.Fatalf("a site without mesh_cidr should load: %v", err)
	}
	if cfg.SiteOf("h1") != "va" {
		t.Fatalf("SiteOf(h1) = %q, want va", cfg.SiteOf("h1"))
	}
}
