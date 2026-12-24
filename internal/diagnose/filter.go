package diagnose

import (
	"net/netip"
	"net/url"
	"regexp"
	"strings"
)

// kind says who runs a filter, which decides what the reader can do about it.
type kind int

const (
	product  kind = iota // a filter that the network's owner installed
	provider             // an internet provider
	device               // a security app on this computer
)

// filter is something that blocks or opens traffic.
type filter struct {
	name string
	kind kind
}

// makers maps text found in certificates and block pages to filters.
var makers = []struct {
	needle string
	filter
}{
	{"fortinet", filter{"Fortinet FortiGate", product}},
	{"fortigate", filter{"Fortinet FortiGate", product}},
	{"fortiguard", filter{"Fortinet FortiGuard", product}},
	{"zscaler", filter{"Zscaler", product}},
	{"palo alto networks", filter{"Palo Alto Networks", product}},
	{"cisco umbrella", filter{"Cisco Umbrella", product}},
	{"opendns", filter{"Cisco Umbrella", product}},
	{"netskope", filter{"Netskope", product}},
	{"sophos", filter{"Sophos", product}},
	{"sonicwall", filter{"SonicWall", product}},
	{"watchguard", filter{"WatchGuard", product}},
	{"blue coat", filter{"Symantec Blue Coat", product}},
	{"bluecoat", filter{"Symantec Blue Coat", product}},
	{"forcepoint", filter{"Forcepoint", product}},
	{"websense", filter{"Forcepoint", product}},
	{"barracuda", filter{"Barracuda", product}},
	{"check point usercheck", filter{"Check Point", product}},
	{"mcafee web gateway", filter{"McAfee Web Gateway", product}},
	{"skyhigh secure web gateway", filter{"Skyhigh Security", product}},
	{"juniper web filtering", filter{"Juniper", product}},
	{"kerio control", filter{"Kerio Control", product}},
	{"netsweeper", filter{"Netsweeper", product}},
	{"lightspeed systems", filter{"Lightspeed Systems", product}},
	{"securly", filter{"Securly", product}},
	{"goguardian", filter{"GoGuardian", product}},
	{"smoothwall", filter{"Smoothwall", product}},
	{"contentkeeper", filter{"ContentKeeper", product}},
	{"iboss", filter{"iboss", product}},
	{"untangle", filter{"Untangle", product}},
	{"safedns", filter{"SafeDNS", product}},
	{"nextdns", filter{"NextDNS", product}},
	{"squid", filter{"Squid proxy", product}},
	{"mitmproxy", filter{"mitmproxy", product}},
	{"pi-hole", filter{"Pi-hole", product}},
	{"kaspersky", filter{"Kaspersky", device}},
	{"eset ssl filter", filter{"ESET", device}},
	{"avast", filter{"Avast", device}},
	{"bitdefender", filter{"Bitdefender", device}},
	{"adguard", filter{"AdGuard", device}},
}

// notices are addresses that lead only to a filter's own block page. Most come
// from the documentation of the product, or from public research by OONI,
// Citizen Lab and Censored Planet.
var notices = []struct {
	address string
	filter
}{
	{"safe.etisalat.ae", filter{"e& (Etisalat)", provider}},
	{"proxy.etisalat.ae", filter{"e& (Etisalat)", provider}},
	{"lighthouse.du.ae", filter{"du", provider}},
	{"restrict.kw.zain.com", filter{"Zain", provider}},
	{"blockpage.bt.com", filter{"BT", provider}},
	{"block.cf.sky.com", filter{"Sky", provider}},
	{"broadbandshield.sky.com", filter{"Sky", provider}},
	{"myaccount.ee.co.uk/anonymous-content-lock", filter{"EE", provider}},
	{"assets.o2.co.uk/18plusaccess", filter{"O2", provider}},
	{"vodafone.co.uk/restricted-content", filter{"Vodafone", provider}},
	{"hotspot.vodafone.de/access_denied", filter{"Vodafone", provider}},
	{"three.co.uk/mobilebroadband_restricted", filter{"Three", provider}},
	{"starhub.com/mda-blocked", filter{"StarHub", provider}},
	{"internetbaik.telkomsel.com/block", filter{"Telkomsel", provider}},
	{"netsafe.indosatooredoo.com", filter{"Indosat Ooredoo", provider}},
	{"blockpage.xl.co.id", filter{"XL Axiata", provider}},
	{"blockdomain.worldlink.com.np", filter{"WorldLink", provider}},
	{"internet.mts.by/blocked", filter{"MTS", provider}},

	{"block.opendns.com", filter{"Cisco Umbrella", product}},
	{"malware.opendns.com", filter{"Cisco Umbrella", product}},
	{"phish.opendns.com", filter{"Cisco Umbrella", product}},
	{"wired.meraki.com:8090/blocked.cgi", filter{"Cisco Meraki", product}},
	{"gateway.zscaler.net", filter{"Zscaler", product}},
	{"gateway.zscalertwo.net", filter{"Zscaler", product}},
	{"notify.bluecoat.com", filter{"Symantec Blue Coat", product}},
	{":15871/cgi-bin/blockpage.cgi", filter{"Forcepoint", product}},
	{":15871/cgi-bin/block_message.cgi", filter{"Forcepoint", product}},
	{"/usercheck/portalmain", filter{"Check Point", product}},
	{"/php/urlblock.php?args=", filter{"Palo Alto Networks", product}},
	{"/webadmin/deny/", filter{"Netsweeper", product}},
	{"/iboss/restricted.html", filter{"iboss", product}},
	{"squidguard.cgi?", filter{"squidGuard", product}},
	{"error.etp.akamai.com", filter{"Akamai", product}},
	{"blockpage-cdn.safedns.com", filter{"SafeDNS", product}},
	{"cfssupport.sonicwall.com", filter{"SonicWall", product}},
}

// umbrella is where Cisco Umbrella's DNS sends blocked names, as published in
// its list of block page addresses.
var umbrella = [2]netip.Addr{netip.MustParseAddr("146.112.61.104"), netip.MustParseAddr("146.112.61.110")}

// filterAt names the filter whose block page lives at an address.
func filterAt(a netip.Addr) filter {
	if a = a.Unmap(); a.Is4() && a.Compare(umbrella[0]) >= 0 && a.Compare(umbrella[1]) <= 0 {
		return filter{"Cisco Umbrella", product}
	}
	return filter{}
}

func maker(text string) filter {
	text = strings.ToLower(text)
	for _, m := range makers {
		if strings.Contains(text, m.needle) {
			return m.filter
		}
	}
	return filter{}
}

// sender matches addresses that a page loads or moves to by itself. Links that
// a reader would have to click are left out, since an article may contain them.
var sender = regexp.MustCompile(`(?i)(?:<i?frame[^>]+src\s*=\s*["']?|http-equiv\s*=\s*["']?refresh[^>]+url\s*=\s*["']?|` +
	`location(?:\.href)?\s*=\s*["']|location\.(?:replace|assign)\(\s*["'])([^"'\s>]+)`)

// notice names the filter whose block page this reply leads to.
func (p page) notice() filter {
	for _, to := range append([]string{p.header.Get("Location")}, p.sends...) {
		to = strings.ToLower(to)
		for _, n := range notices {
			if at := strings.Index(to, n.address); at >= 0 && (n.address[0] == ':' || n.address[0] == '/' || ownAddress(to, at)) {
				return n.filter
			}
		}
	}
	return filter{}
}

// ownAddress reports whether a match starts the address or one of its
// subdomains, so that a name inside a query does not count.
func ownAddress(to string, at int) bool {
	before := to[:at]
	if _, rest, found := strings.Cut(before, "//"); found {
		before = rest
	}
	return !strings.ContainsAny(before, "/?#") && (before == "" || strings.HasSuffix(before, "."))
}

// framed is the other website that a page without words of its own displays.
func (p page) framed() string {
	if len(strings.TrimSpace(p.text)) > 0 || p.title != "" {
		return ""
	}
	for _, to := range p.sends {
		if u, err := url.Parse(to); err == nil && u.Hostname() != "" && (p.url == nil || u.Hostname() != p.url.Hostname()) {
			// Only the name is kept. The rest often holds the reader's address.
			return clean(u.Hostname(), 80)
		}
	}
	return ""
}
