package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/miekg/dns"

	"github.com/piotrekpi/zatrzask/serwer/resolver"
)

type atrapa struct {
	ip  string
	err error
	ile int
}

func (a *atrapa) Zapytaj(_ context.Context, q *dns.Msg) (*dns.Msg, error) {
	a.ile++
	if a.err != nil {
		return nil, a.err
	}
	m := new(dns.Msg).SetReply(q)
	m.Answer = []dns.RR{&dns.A{Hdr: dns.RR_Header{Name: q.Question[0].Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 300}, A: net.ParseIP(a.ip)}}
	return m, nil
}

func TestAwaria(t *testing.T) {
	siec := errors.New("brak połączenia")
	serwer, zapas, teraz := &atrapa{ip: "0.0.0.0"}, &atrapa{ip: "9.9.9.9"}, time.Now()
	p := &przekaznik{serwer: serwer, zapas: zapas, poBledzie: func() {}, teraz: func() time.Time { return teraz }}
	pytaj := func(po time.Duration, chce string) {
		t.Helper()
		teraz = teraz.Add(po)
		odp, err := p.zapytaj(context.Background(), new(dns.Msg).SetQuestion("tiktok.com.", dns.TypeA))
		jest := "błąd"
		if err == nil {
			jest = odp.Answer[0].(*dns.A).A.String()
			if jest == "9.9.9.9" && odp.Answer[0].Header().Ttl != ttlAwaryjny {
				t.Error("odpowiedź awaryjna ma za długi TTL")
			}
		}
		if jest != chce {
			t.Errorf("jest %s, oczekiwano %s", jest, chce)
		}
	}
	pytaj(0, "0.0.0.0")
	serwer.err = siec
	for range 5 {
		pytaj(time.Second, "błąd") // krótka przerwa nie wyłącza blokady
	}
	pytaj(15*time.Second, "9.9.9.9")
	ile := serwer.ile
	pytaj(time.Second, "9.9.9.9")
	if serwer.ile != ile {
		t.Error("podczas awarii serwer powinien być pytany co 10 sekund")
	}
	serwer.err = nil
	pytaj(10*time.Second, "0.0.0.0")

	// Brak internetu: po powrocie sieci od razu pytamy serwer, bez okna bez blokady.
	serwer.err, zapas.err = siec, siec
	for range 5 {
		pytaj(10*time.Second, "błąd")
	}
	serwer.err, zapas.err = nil, nil
	pytaj(0, "0.0.0.0")

	// Błąd dla jednej domeny to nie awaria serwera.
	serwer.err = resolver.ErrOdmowa
	for range 5 {
		pytaj(10*time.Second, "błąd")
	}
}

func TestLacznik(t *testing.T) {
	plik := filepath.Join(t.TempDir(), "ip")
	d := &atrapa{ip: "1.2.3.4"}
	l := &lacznik{host: "a.pl", dns: d, plik: plik}
	ctx := context.Background()
	if l.znajdz(ctx) != "1.2.3.4" || l.znajdz(ctx) != "1.2.3.4" || d.ile != 1 {
		t.Error("adres powinien być zapamiętany")
	}
	d.ip = "5.6.7.8"
	l.uniewaznij()
	if l.znajdz(ctx) != "5.6.7.8" {
		t.Error("po błędzie trzeba sprawdzić adres jeszcze raz")
	}
	d.err = errors.New("zablokowany publiczny DNS")
	if poRestarcie := (&lacznik{host: "a.pl", dns: d, plik: plik}); poRestarcie.znajdz(ctx) != "5.6.7.8" {
		t.Error("adres nie przetrwał restartu")
	}
}

func TestPolaczenie(t *testing.T) {
	stan := "wolne\n"
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/stan/kod" {
			w.Write([]byte(stan))
			return
		}
		q := new(dns.Msg)
		b := make([]byte, 512)
		n, _ := r.Body.Read(b)
		q.Unpack(b[:n])
		m, _ := (&atrapa{ip: "0.0.0.0"}).Zapytaj(r.Context(), q)
		b, _ = m.Pack()
		w.Write(b)
	}))
	defer s.Close()
	p, err := nowePolaczenie(s.URL+"/dns/kod", filepath.Join(t.TempDir(), "ip"))
	if err != nil {
		t.Fatal(err)
	}
	p.klient.Transport.(*http.Transport).TLSClientConfig = s.Client().Transport.(*http.Transport).TLSClientConfig
	zamknij, err := p.przekaznik.uruchom("127.0.0.1:18154")
	if err != nil {
		t.Fatal(err)
	}
	defer zamknij()
	for _, siec := range []string{"udp", "tcp"} {
		odp, _, err := (&dns.Client{Net: siec}).Exchange(new(dns.Msg).SetQuestion("tiktok.com.", dns.TypeA), "127.0.0.1:18154")
		if err != nil || len(odp.Answer) != 1 {
			t.Errorf("%s: %v %v", siec, odp, err)
		}
	}
	if p.blokadaTrwa() {
		t.Error("blokada nie trwa")
	}
	if stan = "zablokowane\n"; !p.blokadaTrwa() {
		t.Error("blokada trwa")
	}
}
