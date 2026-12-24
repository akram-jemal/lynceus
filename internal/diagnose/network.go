package diagnose

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/miekg/dns"
	_ "golang.org/x/crypto/x509roots/fallback" // Certificates for systems without their own.
	"golang.org/x/crypto/x509roots/fallback/bundle"
)

const (
	dnsTimeout  = 4 * time.Second
	tcpTimeout  = 4 * time.Second
	tlsTimeout  = 5 * time.Second
	httpTimeout = 8 * time.Second
	userAgent   = "Mozilla/5.0 (compatible; connectivity-check/1.0)"
)

var (
	errNoSuchName = errors.New("the name does not exist")
	errNoAnswer   = errors.New("no answer")
)

// Network holds the outside world. Tests replace its functions with local ones.
type Network struct {
	// LookupSystem asks the resolver this computer normally uses.
	LookupSystem func(ctx context.Context, host string) ([]netip.Addr, error)
	// LookupPublic asks independent resolvers over HTTPS. Nil disables the
	// outside route.
	LookupPublic func(ctx context.Context, host string) (PublicAnswer, error)
	// Dial opens a TCP connection to an address and port.
	Dial func(ctx context.Context, network, addr string) (net.Conn, error)
	// Roots overrides trusted certificates. Nil uses the system's.
	Roots *x509.CertPool
	// Public overrides the public certificate authorities. Nil uses Mozilla's.
	Public *x509.CertPool
	// HostsFile returns addresses that the local hosts file sets for a name.
	HostsFile func(host string) []string
}

// PublicAnswer is what an independent resolver replied.
type PublicAnswer struct {
	Resolver string
	Addrs    []netip.Addr
}

// SystemNetwork uses this computer's real network.
func SystemNetwork(outside bool) *Network {
	dialer := &net.Dialer{Timeout: tcpTimeout}
	n := &Network{
		LookupSystem: func(ctx context.Context, host string) ([]netip.Addr, error) {
			// The trailing dot stops search domains from being appended.
			addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host+".")
			for i := range addrs {
				addrs[i] = addrs[i].Unmap()
			}
			return addrs, err
		},
		Dial:      dialer.DialContext,
		HostsFile: hostsFile,
	}
	if outside {
		n.LookupPublic = lookupPublic
	}
	return n
}

type publicResolver struct{ name, url string }

// Reached by IP address, so they work even when local DNS does not.
var publicResolvers = []publicResolver{
	{"Cloudflare", "https://1.1.1.1/dns-query"},
	{"Google", "https://8.8.8.8/dns-query"},
	{"Quad9", "https://9.9.9.9/dns-query"},
}

var dohClient = &http.Client{
	Timeout: dnsTimeout,
	Transport: &http.Transport{
		ForceAttemptHTTP2:   true,
		TLSHandshakeTimeout: dnsTimeout,
		IdleConnTimeout:     30 * time.Second,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// lookupPublic asks every public resolver at once. The first one with an
// address wins, and "no such name" needs every reply to agree.
func lookupPublic(ctx context.Context, host string) (PublicAnswer, error) {
	ctx, cancel := context.WithTimeout(ctx, dnsTimeout)
	defer cancel()
	type reply struct {
		answer PublicAnswer
		err    error
	}
	replies := make(chan reply, len(publicResolvers))
	for _, r := range publicResolvers {
		go func() {
			addrs, err := dohLookup(ctx, r.url, host)
			replies <- reply{PublicAnswer{r.name, addrs}, err}
		}()
	}
	var missing *PublicAnswer
	for range publicResolvers {
		r := <-replies
		if r.err == nil && len(r.answer.Addrs) > 0 {
			return r.answer, nil
		}
		if errors.Is(r.err, errNoSuchName) {
			missing = &r.answer
		}
	}
	if missing != nil {
		return *missing, errNoSuchName
	}
	return PublicAnswer{}, errNoAnswer
}

func dohLookup(ctx context.Context, url, host string) ([]netip.Addr, error) {
	query := new(dns.Msg)
	query.SetQuestion(dns.Fqdn(host), dns.TypeA)
	query.Id = 0
	addrs, err := dohQuery(ctx, url, query)
	if err != nil || len(addrs) > 0 {
		return addrs, err
	}
	// The name exists without an IPv4 address. Try IPv6.
	query.SetQuestion(dns.Fqdn(host), dns.TypeAAAA)
	query.Id = 0
	return dohQuery(ctx, url, query)
}

func dohQuery(ctx context.Context, url string, query *dns.Msg) ([]netip.Addr, error) {
	body, err := query.Pack()
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/dns-message")
	req.Header.Set("Accept", "application/dns-message")
	resp, err := dohClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("resolver returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return nil, err
	}
	var msg dns.Msg
	if err := msg.Unpack(data); err != nil {
		return nil, err
	}
	switch msg.Rcode {
	case dns.RcodeSuccess:
	case dns.RcodeNameError:
		return nil, errNoSuchName
	default:
		return nil, fmt.Errorf("resolver replied %s", dns.RcodeToString[msg.Rcode])
	}
	var addrs []netip.Addr
	for _, rr := range msg.Answer {
		var ip net.IP
		switch rr := rr.(type) {
		case *dns.A:
			ip = rr.A
		case *dns.AAAA:
			ip = rr.AAAA
		}
		if addr, ok := netip.AddrFromSlice(ip); ok {
			addrs = append(addrs, addr.Unmap())
		}
	}
	return addrs, nil
}

func hostsFile(host string) []string {
	path := "/etc/hosts"
	if runtime.GOOS == "windows" {
		path = filepath.Join(os.Getenv("SystemRoot"), "System32", "drivers", "etc", "hosts")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return parseHosts(string(data), host)
}

func parseHosts(data, host string) []string {
	var found []string
	for line := range strings.Lines(data) {
		line, _, _ = strings.Cut(line, "#")
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		for _, name := range fields[1:] {
			if strings.EqualFold(strings.TrimSuffix(name, "."), host) {
				found = append(found, fields[0])
			}
		}
	}
	return found
}

func (n *Network) tlsConfig(serverName string) *tls.Config {
	return &tls.Config{ServerName: serverName, RootCAs: n.Roots, MinVersion: tls.VersionTLS12}
}

var mozillaRoots = sync.OnceValue(func() *x509.CertPool {
	pool := x509.NewCertPool()
	for root := range bundle.Roots() {
		if cert, err := x509.ParseCertificate(root.Certificate); err == nil {
			pool.AddCert(cert)
		}
	}
	return pool
})

// public reports whether a public authority vouches for an accepted chain.
func (n *Network) public(chain []*x509.Certificate) bool {
	roots := n.Public
	if roots == nil {
		roots = mozillaRoots()
	}
	intermediates := x509.NewCertPool()
	for _, c := range chain[1:] {
		intermediates.AddCert(c)
	}
	_, err := chain[0].Verify(x509.VerifyOptions{Roots: roots, Intermediates: intermediates})
	return err == nil
}
