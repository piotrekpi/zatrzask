package resolver

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/miekg/dns"
)

type atrapa struct {
	pytania atomic.Int32
	blad    error
}

func (a *atrapa) Zapytaj(_ context.Context, q *dns.Msg) (*dns.Msg, error) {
	a.pytania.Add(1)
	if a.blad != nil {
		return nil, a.blad
	}
	m := new(dns.Msg)
	m.SetReply(q)
	rr, _ := dns.NewRR(q.Question[0].Name + " 86400 IN A 93.184.216.34")
	m.Answer = []dns.RR{rr}
	return m, nil
}

func nowyDoH(a *atrapa, blokada *Reguly, limit bool) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/dns/{token}", &DoH{
		Znajdz: func(t string) (Urzadzenie, bool) {
			return Urzadzenie{Blokada: blokada, Pozwol: func() bool { return !limit }}, t == "dobry"
		},
		Obserwowane: func() *Reguly { return NoweReguly([]string{"tiktok.com"}, nil) },
		Zewnetrzny:  a,
	})
	return mux
}

func pytanie(nazwa string, typ uint16) *dns.Msg {
	m := new(dns.Msg)
	m.SetQuestion(nazwa, typ)
	return m
}

func wyslij(t *testing.T, h http.Handler, q *dns.Msg) (*dns.Msg, *httptest.ResponseRecorder) {
	t.Helper()
	dane, err := q.Pack()
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "/dns/dobry", bytes.NewReader(dane))
	r.Header.Set("Content-Type", typDNS)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("status %d", w.Code)
	}
	odp := new(dns.Msg)
	if err := odp.Unpack(w.Body.Bytes()); err != nil {
		t.Fatal(err)
	}
	if odp.Id != q.Id || !odp.Response {
		t.Fatal("odpowiedź nie pasuje do pytania")
	}
	return odp, w
}

func TestZablokowanaDomena(t *testing.T) {
	a := &atrapa{}
	h := nowyDoH(a, NoweReguly([]string{"tiktok.com"}, nil), false)

	odp, w := wyslij(t, h, pytanie("www.TikTok.com.", dns.TypeA))
	if len(odp.Answer) != 1 || odp.Answer[0].(*dns.A).A.String() != "0.0.0.0" || odp.Answer[0].Header().Ttl != 30 {
		t.Errorf("A: %v", odp)
	}
	if c := w.Header().Get("Cache-Control"); c != "private, max-age=30" {
		t.Errorf("Cache-Control: %q", c)
	}
	odp, _ = wyslij(t, h, pytanie("tiktok.com.", dns.TypeAAAA))
	if len(odp.Answer) != 1 || odp.Answer[0].(*dns.AAAA).AAAA.String() != "::" {
		t.Errorf("AAAA: %v", odp)
	}
	for _, typ := range []uint16{dns.TypeHTTPS, dns.TypeSVCB, dns.TypeCNAME, dns.TypeTXT, dns.TypeANY} {
		odp, _ = wyslij(t, h, pytanie("a.b.tiktok.com.", typ))
		if odp.Rcode != dns.RcodeSuccess || len(odp.Answer) != 0 || len(odp.Ns) != 1 {
			t.Errorf("%s: %v", dns.TypeToString[typ], odp)
		}
	}
	if a.pytania.Load() != 0 {
		t.Error("zablokowana domena trafiła do zewnętrznego DNS")
	}
}

func TestPrzekazywanieITTL(t *testing.T) {
	h := nowyDoH(&atrapa{}, nil, false) // blokada wyłączona
	for nazwa, ttl := range map[string]uint32{"tiktok.com.": 30, "example.com.": 300} {
		odp, _ := wyslij(t, h, pytanie(nazwa, dns.TypeA))
		if len(odp.Answer) != 1 || odp.Answer[0].Header().Ttl != ttl {
			t.Errorf("%s: %v", nazwa, odp)
		}
	}
}

func TestPrivateRelay(t *testing.T) {
	odp, _ := wyslij(t, nowyDoH(&atrapa{}, nil, false), pytanie("mask.icloud.com.", dns.TypeA))
	if odp.Rcode != dns.RcodeNameError {
		t.Errorf("%v", odp)
	}
}

func TestAwariaZewnetrznego(t *testing.T) {
	odp, w := wyslij(t, nowyDoH(&atrapa{blad: errors.New("x")}, nil, false), pytanie("example.com.", dns.TypeA))
	if odp.Rcode != dns.RcodeServerFailure || w.Header().Get("Cache-Control") != "private, max-age=0" {
		t.Errorf("%v %v", odp, w.Header())
	}
}

func TestOdrzucanie(t *testing.T) {
	dobre, _ := pytanie("example.com.", dns.TypeA).Pack()
	odpowiedz := pytanie("example.com.", dns.TypeA)
	odpowiedz.Response = true
	zleOdp, _ := odpowiedz.Pack()
	get := "?dns=" + base64.RawURLEncoding.EncodeToString(dobre)
	for _, p := range []struct {
		nazwa, metoda, sciezka, typ string
		tresc                       []byte
		status                      int
	}{
		{"POST", "POST", "/dns/dobry", typDNS, dobre, 200},
		{"GET", "GET", "/dns/dobry" + get, "", nil, 200},
		{"zły token", "POST", "/dns/zly", typDNS, dobre, 404},
		{"zły token GET", "GET", "/dns/zly" + get, "", nil, 404},
		{"brak tokenu", "POST", "/dns/", typDNS, dobre, 404},
		{"standardowa ścieżka", "GET", "/dns-query" + get, "", nil, 404},
		{"zły typ", "POST", "/dns/dobry", "text/plain", dobre, 415},
		{"za duże", "POST", "/dns/dobry", typDNS, make([]byte, 5000), 413},
		{"za duże GET", "GET", "/dns/dobry?dns=" + strings.Repeat("A", 9000), "", nil, 413},
		{"śmieci", "POST", "/dns/dobry", typDNS, []byte("abc"), 400},
		{"odpowiedź zamiast pytania", "POST", "/dns/dobry", typDNS, zleOdp, 400},
		{"GET bez pytania", "GET", "/dns/dobry", "", nil, 400},
		{"PUT", "PUT", "/dns/dobry", typDNS, dobre, 405},
	} {
		r := httptest.NewRequest(p.metoda, p.sciezka, bytes.NewReader(p.tresc))
		r.Header.Set("Content-Type", p.typ)
		w := httptest.NewRecorder()
		nowyDoH(&atrapa{}, nil, false).ServeHTTP(w, r)
		if w.Code != p.status {
			t.Errorf("%s: status %d, oczekiwano %d", p.nazwa, w.Code, p.status)
		}
	}
	r := httptest.NewRequest("GET", "/dns/dobry"+get, nil)
	w := httptest.NewRecorder()
	nowyDoH(&atrapa{}, nil, true).ServeHTTP(w, r)
	if w.Code != 429 {
		t.Errorf("limit: status %d", w.Code)
	}
}

func TestZewnetrzny(t *testing.T) {
	var ostatnie *dns.Msg
	serwer := func(zmien func(*dns.Msg)) *httptest.Server {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tresc, _ := io.ReadAll(r.Body)
			ostatnie = new(dns.Msg)
			ostatnie.Unpack(tresc)
			m := new(dns.Msg)
			m.SetReply(ostatnie)
			zmien(m)
			dane, _ := m.Pack()
			w.Write(dane)
		}))
		t.Cleanup(s.Close)
		return s
	}
	dziala := serwer(func(*dns.Msg) {})
	servfail := serwer(func(m *dns.Msg) { m.Rcode = dns.RcodeServerFailure })
	podmiana := serwer(func(m *dns.Msg) { m.Question[0].Name = "inna.pl." })

	q := pytanie("example.com.", dns.TypeA)
	q.SetEdns0(4096, false)
	q.IsEdns0().Option = []dns.EDNS0{&dns.EDNS0_SUBNET{Code: dns.EDNS0SUBNET, Family: 1, SourceNetmask: 24, Address: []byte{1, 2, 3, 0}}}
	z := NowyZewnetrzny([]string{"http://127.0.0.1:1", servfail.URL, podmiana.URL, dziala.URL})
	odp, err := z.Zapytaj(context.Background(), q)
	if err != nil || odp.Id != q.Id {
		t.Fatalf("%v %v", odp, err)
	}
	if ostatnie.Id != 0 || len(ostatnie.IsEdns0().Option) != 0 {
		t.Error("do zewnętrznego DNS trafiły dane klienta")
	}
	if len(q.IsEdns0().Option) != 1 {
		t.Error("zmieniono oryginalne pytanie")
	}
	if _, err := NowyZewnetrzny([]string{podmiana.URL}).Zapytaj(context.Background(), q); err == nil {
		t.Error("przyjęto podmienioną odpowiedź")
	}
}
