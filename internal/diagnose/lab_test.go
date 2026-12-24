package diagnose

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	site     = "news.example"
	realIP   = "203.0.113.10"
	filterIP = "198.51.100.7"
)

// lab is a tiny internet on loopback. Each address and port gets a behavior,
// so tests can put a firewall anywhere on the path.
type lab struct {
	t      *testing.T
	ports  map[string]func() (net.Conn, error)
	system func(string) ([]netip.Addr, error)
	public func(string) (PublicAnswer, error)
	roots  *x509.CertPool
	open   *x509.CertPool
	hosts  []string
	base   Baseline
}

func healthy() Baseline {
	return Baseline{Online: true, DNSWorks: true, TrustWorks: true, ClockOK: true}
}

func newLab(t *testing.T) *lab {
	l := &lab{t: t, ports: map[string]func() (net.Conn, error){}, base: healthy()}
	l.system = finds(realIP)
	l.public = func(string) (PublicAnswer, error) {
		return PublicAnswer{"Test resolver", []netip.Addr{netip.MustParseAddr(realIP)}}, nil
	}
	ca := newCA(t, "Trusted Test CA")
	l.roots = x509.NewCertPool()
	l.roots.AddCert(ca.cert)
	l.open = l.roots.Clone()
	l.ports[realIP+":443"] = l.serveTLS(ca.issue(t, site, time.Hour), respond(200, "<title>Daily News</title><h1>Hello</h1>"))
	l.ports[realIP+":80"] = l.serve(respond(200, "<title>Daily News</title>"))
	return l
}

func (l *lab) diagnose() Result {
	l.t.Helper()
	n := &Network{
		LookupSystem: func(_ context.Context, h string) ([]netip.Addr, error) { return l.system(h) },
		Roots:        l.roots,
		Public:       l.open,
		HostsFile:    func(string) []string { return l.hosts },
		Dial: func(_ context.Context, _, addr string) (net.Conn, error) {
			if behave := l.ports[addr]; behave != nil {
				return behave()
			}
			return dropped()
		},
	}
	if l.public != nil {
		n.LookupPublic = func(_ context.Context, h string) (PublicAnswer, error) { return l.public(h) }
	}
	target, err := ParseTarget(site)
	if err != nil {
		l.t.Fatal(err)
	}
	return (&Engine{Net: n, Base: l.base}).Diagnose(context.Background(), target, nil)
}

func finds(ips ...string) func(string) ([]netip.Addr, error) {
	return func(string) ([]netip.Addr, error) {
		var addrs []netip.Addr
		for _, ip := range ips {
			addrs = append(addrs, netip.MustParseAddr(ip))
		}
		return addrs, nil
	}
}

func nxdomain(h string) ([]netip.Addr, error) {
	return nil, &net.DNSError{Err: "no such host", Name: h, IsNotFound: true}
}

func dropped() (net.Conn, error)  { return nil, context.DeadlineExceeded }
func refusing() (net.Conn, error) { return nil, syscall.ECONNREFUSED }

func respond(status int, body string, headers ...string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		for i := 0; i+1 < len(headers); i += 2 {
			w.Header().Set(headers[i], headers[i+1])
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	})
}

func (l *lab) serve(h http.Handler) func() (net.Conn, error) {
	s := httptest.NewServer(h)
	l.t.Cleanup(s.Close)
	return func() (net.Conn, error) { return net.Dial("tcp", s.Listener.Addr().String()) }
}

func (l *lab) serveTLS(cert tls.Certificate, h http.Handler) func() (net.Conn, error) {
	s := httptest.NewUnstartedServer(h)
	s.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	s.Config.ErrorLog = log.New(io.Discard, "", 0)
	s.StartTLS()
	l.t.Cleanup(s.Close)
	return func() (net.Conn, error) { return net.Dial("tcp", s.Listener.Addr().String()) }
}

// sniFilter cuts connections whose first packet names the site, as a firewall
// that filters on SNI does.
type sniFilter struct{ net.Conn }

func (c sniFilter) Write(b []byte) (int, error) {
	if strings.Contains(string(b), site) {
		c.Close()
		return 0, syscall.ECONNRESET
	}
	return c.Conn.Write(b)
}

// broken fails on first use, like a connection reset in transit.
type broken struct{ net.Conn }

func (broken) Write([]byte) (int, error) { return 0, syscall.ECONNRESET }

type authority struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

func newCA(t *testing.T, name string) authority {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name},
		NotBefore: time.Now().Add(-48 * time.Hour), NotAfter: time.Now().Add(48 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return authority{cert, key}
}

func (a authority) issue(t *testing.T, host string, validFor time.Duration) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: host}, DNSNames: []string{host},
		NotBefore: time.Now().Add(-24 * time.Hour), NotAfter: time.Now().Add(validFor),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, a.cert, &key.PublicKey, a.key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}
