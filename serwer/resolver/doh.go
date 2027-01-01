package resolver

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/miekg/dns"
)

const (
	maksZapytanie = 4096
	// Krótki czas ważności sprawia, że włączenie i wyłączenie blokady działa po chwili,
	// a nie dopiero wtedy, gdy urządzenie zapomni stary adres.
	ttlObserwowane = 30
	ttlPozostale   = 300
)

// zawszeUkryte: odpowiedź "nie istnieje" wyłącza iCloud Private Relay i automatyczny DNS
// w Firefoksie. Oba omijałyby ten serwer.
var zawszeUkryte = NoweReguly([]string{"mask.icloud.com", "mask-h2.icloud.com", "use-application-dns.net"}, nil)

// Urzadzenie to wszystko, co resolver musi wiedzieć o autorze zapytania.
type Urzadzenie struct {
	Blokada *Reguly // nil, gdy blokada jest wyłączona
	// Filtr mówi, czy włączone filtry blokują cel. Pytana to nazwa, o którą pyta urządzenie;
	// cel jest inny, gdy strona ukrywa reklamodawcę za własną nazwą (CNAME). nil: brak filtrów.
	Filtr      func(pytana, cel string) bool
	Bezpieczne bool // wymusza bezpieczne wyszukiwanie
	Pozwol     func() bool
}

type DoH struct {
	// Znajdz zwraca urządzenie o danym tajnym adresie.
	Znajdz func(token string) (Urzadzenie, bool)
	// Obserwowane to domeny ze wszystkich list, także gdy blokada jest wyłączona.
	Obserwowane func() *Reguly
	Zewnetrzny  interface {
		Zapytaj(context.Context, *dns.Msg) (*dns.Msg, error)
	}
}

// ServeHTTP celowo nie zapisuje w logach ani domen, ani tajnych adresów.
func (d *DoH) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	u, jest := d.Znajdz(r.PathValue("token"))
	if !jest {
		http.NotFound(w, r)
		return
	}
	if !u.Pozwol() {
		w.Header().Set("Retry-After", "1")
		http.Error(w, "za dużo zapytań", http.StatusTooManyRequests)
		return
	}
	dane, status := odczytaj(w, r)
	if status != 0 {
		http.Error(w, http.StatusText(status), status)
		return
	}
	pytanie := new(dns.Msg)
	if pytanie.Unpack(dane) != nil || pytanie.Response || len(pytanie.Question) != 1 {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	odp := d.odpowiedz(r.Context(), u, pytanie)
	tresc, err := odp.Pack()
	if err != nil {
		slog.Error("nie można zapisać odpowiedzi DNS")
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", typDNS)
	w.Header().Set("Content-Length", strconv.Itoa(len(tresc)))
	w.Header().Set("Cache-Control", "private, max-age="+strconv.FormatUint(uint64(najkrotszyTTL(odp)), 10))
	w.Write(tresc)
}

func odczytaj(w http.ResponseWriter, r *http.Request) ([]byte, int) {
	switch r.Method {
	case http.MethodGet:
		tekst := strings.TrimRight(r.URL.Query().Get("dns"), "=")
		if tekst == "" {
			return nil, http.StatusBadRequest
		}
		if len(tekst) > base64.RawURLEncoding.EncodedLen(maksZapytanie) {
			return nil, http.StatusRequestEntityTooLarge
		}
		dane, err := base64.RawURLEncoding.DecodeString(tekst)
		if err != nil {
			return nil, http.StatusBadRequest
		}
		return dane, 0
	case http.MethodPost:
		if r.Header.Get("Content-Type") != typDNS {
			return nil, http.StatusUnsupportedMediaType
		}
		dane, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maksZapytanie))
		var zaDuze *http.MaxBytesError
		if errors.As(err, &zaDuze) {
			return nil, http.StatusRequestEntityTooLarge
		}
		if err != nil {
			return nil, http.StatusBadRequest
		}
		return dane, 0
	default:
		w.Header().Set("Allow", "GET, POST")
		return nil, http.StatusMethodNotAllowed
	}
}

func (d *DoH) odpowiedz(ctx context.Context, u Urzadzenie, pytanie *dns.Msg) *dns.Msg {
	q := pytanie.Question[0]
	switch {
	case pytanie.Opcode != dns.OpcodeQuery:
		return Blad(pytanie, dns.RcodeNotImplemented)
	case q.Qclass != dns.ClassINET:
		return Blad(pytanie, dns.RcodeRefused)
	case zawszeUkryte.Blokuje(q.Name):
		m := pusta(pytanie)
		m.Rcode = dns.RcodeNameError
		return m
	case u.Blokada.Blokuje(q.Name), u.Filtr != nil && u.Filtr(q.Name, q.Name):
		return zablokowana(pytanie)
	}

	ctx, anuluj := context.WithTimeout(ctx, 7*time.Second)
	defer anuluj()
	var odp *dns.Msg
	var err error
	if cel := bezpiecznyAdres(q.Name); u.Bezpieczne && cel != "" {
		odp, err = d.bezpieczna(ctx, pytanie, cel)
	} else {
		odp, err = d.Zewnetrzny.Zapytaj(ctx, pytanie)
	}
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("zewnętrzny DNS nie odpowiada")
		}
		return Blad(pytanie, dns.RcodeServerFailure)
	}
	if u.Filtr != nil {
		for _, rr := range odp.Answer {
			if c, jest := rr.(*dns.CNAME); jest && u.Filtr(q.Name, c.Target) {
				return zablokowana(pytanie)
			}
		}
	}
	limit := uint32(ttlPozostale)
	if d.Obserwowane().Blokuje(q.Name) {
		limit = ttlObserwowane
	}
	SkrocTTL(odp, limit)
	return odp
}

// zablokowana: A -> 0.0.0.0, AAAA -> ::, a na resztę typów (także HTTPS/65) brak rekordów.
func zablokowana(pytanie *dns.Msg) *dns.Msg {
	q := pytanie.Question[0]
	m := pusta(pytanie)
	naglowek := dns.RR_Header{Name: q.Name, Rrtype: q.Qtype, Class: dns.ClassINET, Ttl: ttlObserwowane}
	switch q.Qtype {
	case dns.TypeA:
		m.Answer, m.Ns = []dns.RR{&dns.A{Hdr: naglowek, A: net.IPv4zero}}, nil
	case dns.TypeAAAA:
		m.Answer, m.Ns = []dns.RR{&dns.AAAA{Hdr: naglowek, AAAA: net.IPv6zero}}, nil
	}
	return m
}

// pusta zwraca odpowiedź bez rekordów. SOA mówi, jak długo wolno ją pamiętać.
func pusta(pytanie *dns.Msg) *dns.Msg {
	m := Blad(pytanie, dns.RcodeSuccess)
	m.Ns = []dns.RR{&dns.SOA{
		Hdr: dns.RR_Header{Name: pytanie.Question[0].Name, Rrtype: dns.TypeSOA, Class: dns.ClassINET, Ttl: ttlObserwowane},
		Ns:  "zatrzask.invalid.", Mbox: "zatrzask.invalid.",
		Serial: 1, Refresh: 3600, Retry: 600, Expire: 86400, Minttl: ttlObserwowane,
	}}
	return m
}

// Blad zwraca pustą odpowiedź z podanym kodem.
func Blad(pytanie *dns.Msg, kod int) *dns.Msg {
	m := new(dns.Msg)
	m.SetRcode(pytanie, kod)
	m.RecursionAvailable = true
	if opt := pytanie.IsEdns0(); opt != nil {
		m.SetEdns0(1232, opt.Do())
	}
	return m
}

// SkrocTTL ogranicza czas, przez który urządzenie pamięta odpowiedź.
func SkrocTTL(m *dns.Msg, limit uint32) {
	for _, czesc := range [][]dns.RR{m.Answer, m.Ns, m.Extra} {
		for _, rr := range czesc {
			if h := rr.Header(); h.Rrtype != dns.TypeOPT {
				h.Ttl = min(h.Ttl, limit)
				if soa, ok := rr.(*dns.SOA); ok {
					soa.Minttl = min(soa.Minttl, limit)
				}
			}
		}
	}
}

func najkrotszyTTL(m *dns.Msg) uint32 {
	if m.Rcode != dns.RcodeSuccess && m.Rcode != dns.RcodeNameError {
		return 0
	}
	ttl, jest := uint32(ttlPozostale), false
	for _, czesc := range [][]dns.RR{m.Answer, m.Ns} {
		for _, rr := range czesc {
			ttl, jest = min(ttl, rr.Header().Ttl), true
		}
	}
	if !jest {
		return 0
	}
	return ttl
}
