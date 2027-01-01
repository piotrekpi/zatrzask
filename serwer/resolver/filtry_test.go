package resolver

import (
	"context"
	"strings"
	"testing"

	"github.com/miekg/dns"
)

// stala odpowiada rekordami z mapy i pamięta, o co pytano.
type stala struct {
	rekordy map[string][]string
	pytano  []string
}

func (s *stala) Zapytaj(_ context.Context, q *dns.Msg) (*dns.Msg, error) {
	s.pytano = append(s.pytano, q.Question[0].Name)
	m := new(dns.Msg)
	m.SetReply(q)
	for _, r := range s.rekordy[q.Question[0].Name] {
		rr, _ := dns.NewRR(r)
		m.Answer = append(m.Answer, rr)
	}
	return m, nil
}

func TestFiltrICNAME(t *testing.T) {
	z := &stala{rekordy: map[string][]string{
		"sklep.pl.":   {"sklep.pl. 900 IN A 1.1.1.1"},
		"x.sklep.pl.": {"x.sklep.pl. 900 IN CNAME sklep.sledzi.com.", "sklep.sledzi.com. 900 IN A 2.2.2.2"},
	}}
	d := &DoH{Zewnetrzny: z, Obserwowane: func() *Reguly { return nil }}
	u := Urzadzenie{Filtr: func(_, cel string) bool { return strings.HasSuffix(strings.TrimSuffix(cel, "."), "sledzi.com") }}
	adres := func(u Urzadzenie, n string) string {
		odp := d.odpowiedz(context.Background(), u, pytanie(n, dns.TypeA))
		return odp.Answer[len(odp.Answer)-1].(*dns.A).A.String()
	}
	if adres(u, "a.sledzi.com.") != "0.0.0.0" || len(z.pytano) != 0 {
		t.Error("filtr nie działa albo pytanie wyszło na zewnątrz")
	}
	if adres(u, "x.sklep.pl.") != "0.0.0.0" {
		t.Error("reklamodawca ukryty za CNAME")
	}
	if adres(u, "sklep.pl.") != "1.1.1.1" || adres(Urzadzenie{}, "x.sklep.pl.") != "2.2.2.2" {
		t.Error("zablokowano zwykłą stronę")
	}
}

func TestBezpieczneWyszukiwanie(t *testing.T) {
	for n, chce := range map[string]string{
		"www.google.com.": "forcesafesearch.google.com.", "WWW.Google.pl": "forcesafesearch.google.com.",
		"www.google.co.uk": "forcesafesearch.google.com.", "www.google.com.br": "forcesafesearch.google.com.",
		"www.bing.com": "strict.bing.com.", "duckduckgo.com": "safe.duckduckgo.com.",
		"google.com": "", "mail.google.com": "", "www.google.evil.pl": "", "www.google.com.evil.pl": "", "forcesafesearch.google.com": "",
	} {
		if b := bezpiecznyAdres(n); b != chce {
			t.Errorf("%s: %q", n, b)
		}
	}
	z := &stala{rekordy: map[string][]string{
		"forcesafesearch.google.com.": {"forcesafesearch.google.com. 900 IN A 216.239.38.120"},
		"www.google.pl.":              {"www.google.pl. 900 IN A 9.9.9.9"},
	}}
	d := &DoH{Zewnetrzny: z, Obserwowane: func() *Reguly { return nil }}
	odp := d.odpowiedz(context.Background(), Urzadzenie{Bezpieczne: true}, pytanie("www.google.pl.", dns.TypeA))
	if len(odp.Answer) != 2 || odp.Answer[0].(*dns.CNAME).Target != "forcesafesearch.google.com." ||
		odp.Answer[1].(*dns.A).A.String() != "216.239.38.120" || odp.Question[0].Name != "www.google.pl." || odp.Answer[1].Header().Ttl != 30 {
		t.Errorf("%v", odp)
	}
	if odp = d.odpowiedz(context.Background(), Urzadzenie{Bezpieczne: true}, pytanie("www.google.pl.", dns.TypeHTTPS)); len(odp.Answer) != 0 {
		t.Errorf("HTTPS: %v", odp)
	}
	if odp = d.odpowiedz(context.Background(), Urzadzenie{}, pytanie("www.google.pl.", dns.TypeA)); odp.Answer[0].(*dns.A).A.String() != "9.9.9.9" {
		t.Error("bez filtra 18+ Google ma działać zwyczajnie")
	}
}
