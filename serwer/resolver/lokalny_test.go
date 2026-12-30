package resolver

import (
	"net"
	"net/netip"
	"strings"
	"testing"

	"github.com/miekg/dns"
)

func TestLokalnyRozpoznawanie(t *testing.T) {
	oba, tylkoMac := &Lokalny{Ten: "mac", Siec: func(netip.Addr) string { return "telefon" }}, &Lokalny{Ten: "mac"}
	for ip, chce := range map[string]string{"127.0.0.1": "mac", "192.168.77.77": "telefon", "10.99.1.2": "telefon", "8.8.8.8": "", "2001:db8::1": ""} {
		if jest := oba.rozpoznaj(&net.UDPAddr{IP: net.ParseIP(ip), Port: 5}); jest != chce {
			t.Errorf("%s: %q, oczekiwano %q", ip, jest, chce)
		}
	}
	if tylkoMac.rozpoznaj(&net.UDPAddr{IP: net.ParseIP("192.168.77.77"), Port: 5}) != "" {
		t.Error("telefon obsłużony mimo trybu tylko dla Maca")
	}
}

func TestLokalnyDNS(t *testing.T) {
	l := &Lokalny{
		DoH: &DoH{Obserwowane: func() *Reguly { return nil }, Zewnetrzny: &atrapa{}},
		Ten: "mac",
		ZnajdzID: func(id string) (Urzadzenie, bool) {
			return Urzadzenie{Blokada: NoweReguly([]string{"tiktok.com"}, nil), Pozwol: func() bool { return true }}, id == "mac"
		},
	}
	zamknij, err := l.Uruchom("127.0.0.1:18153")
	if err != nil {
		t.Fatal(err)
	}
	defer zamknij()
	for _, siec := range []string{"udp", "tcp"} {
		for nazwa, chce := range map[string]string{"www.tiktok.com.": "0.0.0.0", "example.com.": "93.184.216.34"} {
			odp, _, err := (&dns.Client{Net: siec}).Exchange(pytanie(nazwa, dns.TypeA), "127.0.0.1:18153")
			if err != nil || len(odp.Answer) != 1 || !strings.HasSuffix(odp.Answer[0].String(), "\t"+chce) {
				t.Errorf("%s %s: %v %v", siec, nazwa, odp, err)
			}
		}
	}
	if _, err := l.Uruchom("127.0.0.1:18153"); err == nil {
		t.Error("zajęty port nie dał błędu")
	}
}
