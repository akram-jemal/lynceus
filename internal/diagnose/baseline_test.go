package diagnose

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/netip"
	"testing"
	"time"
)

func TestBaseline(t *testing.T) {
	portal := func(status int, body string, age time.Duration) http.Handler {
		return respond(status, body, "Date", time.Now().Add(-age).UTC().Format(http.TimeFormat))
	}
	fine := portal(http.StatusNoContent, "", 0)
	tests := []struct {
		name   string
		portal http.Handler
		sites  bool // the known-good sites answer
		dns    bool
		check  func(Baseline) bool
	}{
		{"healthy", fine, true, true, func(b Baseline) bool { return b.Online && b.DNSWorks && b.ClockOK && !b.Captive }},
		{"certificates do not verify", fine, true, true, func(b Baseline) bool { return b.Online && !b.TrustWorks }},
		{"DNS is down", fine, false, false, func(b Baseline) bool { return !b.Online && !b.DNSWorks }},
		{"offline", nil, false, true, func(b Baseline) bool { return !b.Online && !b.Captive }},
		{"wrong clock", portal(http.StatusNoContent, "", 72*time.Hour), true, true, func(b Baseline) bool { return !b.ClockOK }},
		{"sign-in redirect", respond(302, "", "Location", "http://10.0.0.1/login"), false, true, func(b Baseline) bool { return b.Captive }},
		{"sign-in page", portal(200, "Welcome, please accept", 0), false, true, func(b Baseline) bool { return b.Captive }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			l := newLab(t)
			if !tt.sites {
				l.ports[realIP+":443"] = dropped
			}
			n := &Network{
				Roots: l.roots, Public: l.open,
				LookupSystem: func(ctx context.Context, h string) ([]netip.Addr, error) {
					if !tt.dns {
						return nxdomain(h)
					}
					return finds(realIP)(h)
				},
				Dial: func(_ context.Context, _, addr string) (net.Conn, error) {
					if addr == "connectivitycheck.gstatic.com:80" {
						if tt.portal == nil {
							return nil, io.ErrUnexpectedEOF
						}
						return l.serve(tt.portal)()
					}
					return l.ports[addr]()
				},
			}
			if b := CheckBaseline(context.Background(), n); !tt.check(b) {
				t.Errorf("got %+v", b)
			}
		})
	}
}
