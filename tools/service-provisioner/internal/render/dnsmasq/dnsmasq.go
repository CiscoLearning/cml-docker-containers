package dnsmasq

import (
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/CiscoLearning/cml-docker-containers/tools/service-provisioner/internal/app"
)

type Renderer struct{}

type Provision struct {
	ProvisioningVersion int      `json:"provisioningVersion"`
	Interfaces          []string `json:"interfaces"`
	Debug               bool     `json:"debug"`
	DNS                 DNS      `json:"dns"`
	DHCP                *DHCP    `json:"dhcp,omitempty"`
}

type DNS struct {
	BogusPrivate bool       `json:"bogusPrivate"`
	CacheSize    *int       `json:"cacheSize"`
	Domain       string     `json:"domain"`
	DomainNeeded bool       `json:"domainNeeded"`
	ExpandHosts  bool       `json:"expandHosts"`
	LocalRecords []Record   `json:"localRecords"`
	Upstreams    []Upstream `json:"upstreams"`
}

type DHCP struct {
	Authoritative bool          `json:"authoritative"`
	Pools         []DHCPPool    `json:"pools"`
	Reservations  []Reservation `json:"reservations"`
	Options       DHCPOptions   `json:"options"`
}

type DHCPPool struct {
	ID        string      `json:"id"`
	Interface string      `json:"interface"`
	Subnet    string      `json:"subnet"`
	Start     string      `json:"start"`
	End       string      `json:"end"`
	LeaseTime string      `json:"leaseTime"`
	Options   DHCPOptions `json:"options"`
}

type Reservation struct {
	ID         string `json:"id"`
	MACAddress string `json:"macAddress"`
	ClientID   string `json:"clientId"`
	Address    string `json:"address"`
	Hostname   string `json:"hostname"`
	LeaseTime  string `json:"leaseTime"`
}

type DHCPOptions struct {
	Routers               []string      `json:"routers"`
	DNSServers            []string      `json:"dnsServers"`
	DomainSearch          []string      `json:"domainSearch"`
	NTPServers            []string      `json:"ntpServers"`
	ClasslessStaticRoutes []StaticRoute `json:"classlessStaticRoutes"`
}

type StaticRoute struct {
	Destination string `json:"destination"`
	Gateway     string `json:"gateway"`
}

type Record struct {
	Name      string   `json:"name"`
	Aliases   []string `json:"aliases"`
	Addresses []string `json:"addresses"`
}
type Upstream struct {
	Address string `json:"address"`
	Domain  string `json:"domain"`
}

func (Renderer) Generate(raw app.Provision, outputDir string) error {
	var provision Provision
	if err := app.Decode(raw, &provision); err != nil {
		return err
	}
	if err := validate(provision); err != nil {
		return err
	}
	config, err := renderConfig(provision)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	if err := os.WriteFile(filepath.Join(outputDir, "dnsmasq.conf"), []byte(config), 0o644); err != nil {
		return fmt.Errorf("write dnsmasq configuration: %w", err)
	}
	return nil
}

func validate(p Provision) error {
	if len(p.Interfaces) == 0 {
		return fmt.Errorf("dnsmasq requires at least one interface")
	}
	interfaces := map[string]bool{}
	for _, n := range p.Interfaces {
		if !isContainerInterface(n) {
			return fmt.Errorf("invalid interface name %q: must match eth[0-9]+", n)
		}
		interfaces[n] = true
	}
	if p.DNS.CacheSize != nil && *p.DNS.CacheSize < 0 {
		return fmt.Errorf("dns.cacheSize must not be negative")
	}
	for _, u := range p.DNS.Upstreams {
		if a, e := netip.ParseAddr(u.Address); e != nil || !a.IsValid() {
			return fmt.Errorf("invalid DNS upstream address %q", u.Address)
		}
		if strings.ContainsAny(u.Domain, "\r\n/") {
			return fmt.Errorf("invalid DNS upstream domain %q", u.Domain)
		}
	}
	for _, r := range p.DNS.LocalRecords {
		if strings.TrimSpace(r.Name) == "" || len(r.Addresses) == 0 {
			return fmt.Errorf("each local DNS record requires a name and addresses")
		}
		for _, n := range append([]string{r.Name}, r.Aliases...) {
			if strings.TrimSpace(n) == "" || strings.ContainsAny(n, "\r\n, ") {
				return fmt.Errorf("invalid local DNS record name %q", n)
			}
		}
		for _, a := range r.Addresses {
			if _, e := netip.ParseAddr(a); e != nil {
				return fmt.Errorf("invalid local DNS record address %q", a)
			}
		}
	}
	if p.DHCP == nil {
		return nil
	}
	if len(p.DHCP.Pools) == 0 {
		if p.DHCP.Authoritative {
			return fmt.Errorf("authoritative dhcp requires at least one pool")
		}
		if len(p.DHCP.Reservations) > 0 {
			return fmt.Errorf("dhcp reservations require at least one pool")
		}
		if !emptyOptions(p.DHCP.Options) {
			return fmt.Errorf("dhcp options require at least one pool")
		}
		return nil
	}
	ids := map[string]bool{}
	addresses := map[string]bool{}
	identifiers := map[string]bool{}
	subnets := make([]netip.Prefix, 0, len(p.DHCP.Pools))
	for _, pool := range p.DHCP.Pools {
		if !interfaces[pool.Interface] {
			return fmt.Errorf("dhcp pool %q uses unknown interface %q", pool.ID, pool.Interface)
		}
		if pool.ID == "" || ids[pool.ID] {
			return fmt.Errorf("duplicate or empty DHCP pool id %q", pool.ID)
		}
		ids[pool.ID] = true
		prefix, e := netip.ParsePrefix(pool.Subnet)
		if e != nil || !prefix.Addr().Is4() {
			return fmt.Errorf("invalid DHCP pool subnet %q", pool.Subnet)
		}
		prefix = prefix.Masked()
		subnets = append(subnets, prefix)
		start, e := netip.ParseAddr(pool.Start)
		if e != nil || !start.Is4() {
			return fmt.Errorf("invalid DHCP pool start %q", pool.Start)
		}
		end, e := netip.ParseAddr(pool.End)
		if e != nil || !end.Is4() {
			return fmt.Errorf("invalid DHCP pool end %q", pool.End)
		}
		if !prefix.Contains(start) || !prefix.Contains(end) || start.Compare(end) > 0 {
			return fmt.Errorf("DHCP pool %q range must be ordered and inside subnet", pool.ID)
		}
		if e := validateOptions(pool.Options); e != nil {
			return fmt.Errorf("DHCP pool %q options: %w", pool.ID, e)
		}
	}
	if e := validateOptions(p.DHCP.Options); e != nil {
		return fmt.Errorf("dhcp options: %w", e)
	}
	reservationIDs := map[string]bool{}
	for _, r := range p.DHCP.Reservations {
		if r.ID == "" {
			return fmt.Errorf("DHCP reservation id is required")
		}
		if reservationIDs[r.ID] {
			return fmt.Errorf("duplicate DHCP reservation id %q", r.ID)
		}
		reservationIDs[r.ID] = true
		if (r.MACAddress == "") == (r.ClientID == "") {
			return fmt.Errorf("DHCP reservation %q requires exactly one identifier", r.ID)
		}
		key := r.MACAddress
		if key == "" {
			key = r.ClientID
		}
		if identifiers[key] {
			return fmt.Errorf("duplicate DHCP reservation identifier %q", key)
		}
		identifiers[key] = true
		a, e := netip.ParseAddr(r.Address)
		if e != nil || !a.Is4() {
			return fmt.Errorf("invalid DHCP reservation address %q", r.Address)
		}
		if addresses[r.Address] {
			return fmt.Errorf("duplicate DHCP reservation address %q", r.Address)
		}
		addresses[r.Address] = true
		inside := false
		for _, s := range subnets {
			inside = inside || s.Contains(a)
		}
		if !inside {
			return fmt.Errorf("DHCP reservation %q address is outside all pool subnets", r.ID)
		}
	}
	return nil
}

func isContainerInterface(name string) bool {
	if len(name) < 4 || !strings.HasPrefix(name, "eth") {
		return false
	}
	for _, r := range name[3:] {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func emptyOptions(o DHCPOptions) bool {
	return len(o.Routers) == 0 && len(o.DNSServers) == 0 && len(o.DomainSearch) == 0 && len(o.NTPServers) == 0 && len(o.ClasslessStaticRoutes) == 0
}

func validateOptions(o DHCPOptions) error {
	for _, list := range [][]string{o.Routers, o.DNSServers, o.NTPServers} {
		for _, s := range list {
			a, e := netip.ParseAddr(s)
			if e != nil || !a.Is4() {
				return fmt.Errorf("invalid IPv4 address %q", s)
			}
		}
	}
	for _, d := range o.DomainSearch {
		if d == "" || strings.ContainsAny(d, "\r\n, /") {
			return fmt.Errorf("invalid domain search %q", d)
		}
	}
	for _, r := range o.ClasslessStaticRoutes {
		p, e := netip.ParsePrefix(r.Destination)
		if e != nil || !p.Addr().Is4() {
			return fmt.Errorf("invalid route destination %q", r.Destination)
		}
		g, e := netip.ParseAddr(r.Gateway)
		if e != nil || !g.Is4() {
			return fmt.Errorf("invalid route gateway %q", r.Gateway)
		}
	}
	return nil
}

func renderConfig(p Provision) (string, error) {
	var lines []string
	lines = append(lines, "# Generated by service-provisioner; do not edit.")
	interfaces := append([]string(nil), p.Interfaces...)
	sort.Strings(interfaces)
	for _, n := range interfaces {
		lines = append(lines, "interface="+n)
	}
	lines = append(lines, "bind-interfaces")
	if p.DNS.DomainNeeded {
		lines = append(lines, "domain-needed")
	}
	if p.DNS.BogusPrivate {
		lines = append(lines, "bogus-priv")
	}
	if p.DNS.ExpandHosts {
		lines = append(lines, "expand-hosts")
	}
	if p.DNS.Domain != "" {
		if strings.ContainsAny(p.DNS.Domain, "\r\n/ ") {
			return "", fmt.Errorf("invalid DNS domain %q", p.DNS.Domain)
		}
		lines = append(lines, "domain="+p.DNS.Domain)
		lines = append(lines, "local=/"+p.DNS.Domain+"/")
	}
	if len(p.DNS.Upstreams) == 0 {
		lines = append(lines, "no-resolv")
	}
	lines = append(lines, "no-hosts")
	if p.Debug {
		lines = append(lines, "log-queries", "log-dhcp")
	}
	if p.DNS.CacheSize != nil {
		lines = append(lines, fmt.Sprintf("cache-size=%d", *p.DNS.CacheSize))
	}
	up := append([]Upstream(nil), p.DNS.Upstreams...)
	sort.Slice(up, func(i, j int) bool { return up[i].Domain+up[i].Address < up[j].Domain+up[j].Address })
	for _, u := range up {
		if u.Domain == "" {
			lines = append(lines, "server="+u.Address)
		} else {
			lines = append(lines, "server=/"+u.Domain+"/"+u.Address)
		}
	}
	for _, r := range p.DNS.LocalRecords {
		names := append([]string{r.Name}, r.Aliases...)
		lines = append(lines, "host-record="+strings.Join(append(names, r.Addresses...), ","))
	}
	if p.DHCP != nil && len(p.DHCP.Pools) > 0 {
		if p.DHCP.Authoritative {
			lines = append(lines, "dhcp-authoritative")
		}
		appendOptions(&lines, p.DHCP.Options, "")
		for _, pool := range p.DHCP.Pools {
			tag := "pool-" + pool.ID
			prefix, _ := netip.ParsePrefix(pool.Subnet)
			mask := ipv4Mask(prefix.Bits())
			lines = append(lines, fmt.Sprintf("dhcp-range=set:%s,%s,%s,%s,%s", tag, pool.Start, pool.End, mask, pool.LeaseTime))
			appendOptions(&lines, pool.Options, tag)
		}
		for _, r := range p.DHCP.Reservations {
			id := r.MACAddress
			if id == "" {
				id = "id:" + r.ClientID
			}
			parts := []string{id}
			if r.Hostname != "" {
				parts = append(parts, r.Hostname)
			}
			parts = append(parts, r.Address)
			if r.LeaseTime != "" {
				parts = append(parts, r.LeaseTime)
			}
			lines = append(lines, "dhcp-host="+strings.Join(parts, ","))
		}
	}
	return strings.Join(lines, "\n") + "\n", nil
}

func ipv4Mask(bits int) string {
	var octets [4]uint8
	for index := range octets {
		remaining := bits - index*8
		switch {
		case remaining >= 8:
			octets[index] = 255
		case remaining > 0:
			octets[index] = uint8(255 ^ ((1 << (8 - remaining)) - 1))
		}
	}
	return fmt.Sprintf("%d.%d.%d.%d", octets[0], octets[1], octets[2], octets[3])
}

func appendOptions(lines *[]string, o DHCPOptions, tag string) {
	prefix := ""
	if tag != "" {
		prefix = "tag:" + tag + ","
	}
	for _, a := range o.Routers {
		*lines = append(*lines, "dhcp-option="+prefix+"option:router,"+a)
	}
	for _, a := range o.DNSServers {
		*lines = append(*lines, "dhcp-option="+prefix+"option:dns-server,"+a)
	}
	for _, d := range o.DomainSearch {
		*lines = append(*lines, "dhcp-option="+prefix+"option:domain-search,"+d)
	}
	for _, a := range o.NTPServers {
		*lines = append(*lines, "dhcp-option="+prefix+"option:ntp-server,"+a)
	}
	for _, r := range o.ClasslessStaticRoutes {
		*lines = append(*lines, "dhcp-option="+prefix+"option:classless-static-route,"+r.Destination+","+r.Gateway)
	}
}
