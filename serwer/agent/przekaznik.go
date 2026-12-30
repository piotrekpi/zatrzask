// Program dla Windows: działa jako usługa, odbiera zapytania DNS tego komputera
// i przekazuje je szyfrowanym połączeniem na serwer Zatrzask.
package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/miekg/dns"

	"github.com/piotrekpi/zatrzask/serwer/resolver"
)

const (
	// Serwer uznajemy za niedostępny dopiero po kilku błędach rozłożonych w czasie.
	// Jeden zgubiony pakiet nie może wyłączyć blokady.
	bledyDoAwarii = 3
	czasDoAwarii  = 15 * time.Second
	przerwaProby  = 10 * time.Second // co tyle podczas awarii sprawdzamy, czy serwer wrócił
	ttlAwaryjny   = 30
)

type pytacz interface {
	Zapytaj(context.Context, *dns.Msg) (*dns.Msg, error)
}

// przekaznik pyta serwer Zatrzask, a gdy ten nie działa, publiczny DNS. Tak samo zachowują się
// profile na iPhonie i Macu od wersji 26: awaria serwera nie odcina internetu.
type przekaznik struct {
	serwer, zapas pytacz
	poBledzie     func() // wywoływane po każdym nieudanym połączeniu z serwerem
	teraz         func() time.Time

	mu      sync.Mutex
	bledy   int
	od      time.Time // pierwszy błąd z serii
	awaria  bool
	ostatni time.Time // ostatni błąd
}

func (p *przekaznik) ServeDNS(w dns.ResponseWriter, q *dns.Msg) {
	if q.Response || len(q.Question) != 1 {
		return
	}
	ctx, anuluj := context.WithTimeout(context.Background(), 9*time.Second)
	defer anuluj()
	odp, err := p.zapytaj(ctx, q)
	if err != nil {
		odp = resolver.Blad(q, dns.RcodeServerFailure)
	}
	if _, udp := w.RemoteAddr().(*net.UDPAddr); udp {
		rozmiar := dns.MinMsgSize
		if opt := q.IsEdns0(); opt != nil {
			rozmiar = max(int(opt.UDPSize()), dns.MinMsgSize)
		}
		odp.Truncate(rozmiar)
	}
	w.WriteMsg(odp)
}

func (p *przekaznik) zapytaj(ctx context.Context, q *dns.Msg) (*dns.Msg, error) {
	p.mu.Lock()
	omin := p.awaria && p.teraz().Sub(p.ostatni) < przerwaProby
	p.mu.Unlock()
	if !omin {
		odp, err := p.serwer.Zapytaj(ctx, q)
		if err == nil || errors.Is(err, resolver.ErrOdmowa) {
			p.wyzeruj()
			return odp, err
		}
		p.poBledzie()
		if !p.zanotujBlad() {
			return nil, err
		}
	}
	odp, err := p.zapas.Zapytaj(ctx, q)
	if err != nil {
		// Nie działa nic, więc to brak internetu, a nie awaria serwera.
		// Po powrocie sieci najpierw znowu pytamy serwer.
		p.wyzeruj()
		return nil, err
	}
	resolver.SkrocTTL(odp, ttlAwaryjny)
	return odp, nil
}

func (p *przekaznik) wyzeruj() {
	p.mu.Lock()
	p.bledy, p.awaria = 0, false
	p.mu.Unlock()
}

func (p *przekaznik) zanotujBlad() (awaria bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ostatni = p.teraz()
	if p.bledy == 0 {
		p.od = p.ostatni
	}
	p.bledy++
	p.awaria = p.awaria || p.bledy >= bledyDoAwarii && p.ostatni.Sub(p.od) >= czasDoAwarii
	return p.awaria
}

// uruchom nasłuchuje na UDP i TCP pod podanym adresem.
func (p *przekaznik) uruchom(adres string) (zamknij func(), err error) {
	udp, err := net.ListenPacket("udp", adres)
	if err != nil {
		return nil, err
	}
	tcp, err := net.Listen("tcp", adres)
	if err != nil {
		udp.Close()
		return nil, err
	}
	go (&dns.Server{PacketConn: udp, Handler: p}).ActivateAndServe()
	go (&dns.Server{Listener: tcp, Handler: p}).ActivateAndServe()
	return func() { udp.Close(); tcp.Close() }, nil
}

// lacznik zna adres IP serwera Zatrzask. Nie może zapytać o niego systemu, bo system pyta nas.
type lacznik struct {
	host string
	dns  pytacz
	plik string // tu pamięta ostatni działający adres, na wypadek sieci z zablokowanym publicznym DNS

	mu    sync.Mutex
	ip    string
	stary bool
}

func (l *lacznik) polacz(ctx context.Context, siec, adres string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(adres)
	if err != nil {
		return nil, err
	}
	if host == l.host && net.ParseIP(host) == nil {
		if host = l.znajdz(ctx); host == "" {
			return nil, errors.New("nie znam adresu IP serwera")
		}
	}
	return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, siec, net.JoinHostPort(host, port))
}

func (l *lacznik) znajdz(ctx context.Context) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.ip == "" {
		if b, err := os.ReadFile(l.plik); err == nil && net.ParseIP(string(b)) != nil {
			l.ip = string(b)
		}
	}
	if l.ip != "" && !l.stary {
		return l.ip
	}
	odp, err := l.dns.Zapytaj(ctx, new(dns.Msg).SetQuestion(dns.Fqdn(l.host), dns.TypeA))
	if err != nil {
		return l.ip
	}
	for _, rr := range odp.Answer {
		if a, ok := rr.(*dns.A); ok {
			if nowy := a.A.String(); nowy != l.ip {
				l.ip = nowy
				os.WriteFile(l.plik, []byte(nowy), 0o644)
			}
			l.stary = false
			break
		}
	}
	return l.ip
}

// zapytajSystem korzysta ze zwykłego DNS, gdy sieć blokuje publiczny. Tylko podczas instalacji.
func (l *lacznik) zapytajSystem(ctx context.Context) {
	if l.znajdz(ctx) != "" {
		return
	}
	ip, _ := net.DefaultResolver.LookupIP(ctx, "ip4", l.host)
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(ip) > 0 {
		l.ip, l.stary = ip[0].String(), false
	}
}

func (l *lacznik) uniewaznij() {
	l.mu.Lock()
	l.stary = true
	l.mu.Unlock()
}

type polaczenie struct {
	lacznik    *lacznik
	przekaznik *przekaznik
	klient     *http.Client
	stan       string // adres, pod którym serwer mówi, czy trwa blokada
}

// nowePolaczenie: adres to https://serwer/dns/<tajny kod>, plik to miejsce na adres IP serwera.
func nowePolaczenie(adres, plik string) (*polaczenie, error) {
	u, err := url.Parse(adres)
	if err != nil {
		return nil, err
	}
	zapas := resolver.NowyZewnetrzny([]string{"https://1.1.1.1/dns-query", "https://8.8.8.8/dns-query"})
	l := &lacznik{host: u.Hostname(), dns: zapas, plik: plik}
	serwer := resolver.NowyZewnetrzny([]string{adres})
	t := serwer.Klient.Transport.(*http.Transport)
	t.DialContext, t.Proxy = l.polacz, nil
	return &polaczenie{
		lacznik: l,
		przekaznik: &przekaznik{
			serwer: serwer, zapas: zapas, teraz: time.Now,
			poBledzie: func() { l.uniewaznij(); t.CloseIdleConnections() },
		},
		klient: serwer.Klient,
		stan:   strings.Replace(adres, "/dns/", "/stan/", 1),
	}, nil
}

// blokadaTrwa pyta serwer. Przy braku odpowiedzi zwraca false, żeby awaria serwera nie uwięziła programu.
func (p *polaczenie) blokadaTrwa() bool {
	r, err := p.klient.Get(p.stan)
	if err != nil {
		return false
	}
	defer r.Body.Close()
	b := make([]byte, 20)
	n, _ := r.Body.Read(b)
	return r.StatusCode == http.StatusOK && strings.TrimSpace(string(b[:n])) == "zablokowane"
}
