// Package resolver zawiera reguły blokowania i serwer DNS-over-HTTPS.
package resolver

import (
	"errors"
	"net"
	"strings"

	"golang.org/x/net/idna"
	"golang.org/x/net/publicsuffix"
)

var ErrZlaDomena = errors.New("to nie jest poprawna domena")

// NormalizujDomene zamienia to, co wpisze człowiek (np. "https://www.Żółw.pl/abc"),
// na postać używaną w regułach ("www.xn--w-uga1v8h.pl").
func NormalizujDomene(tekst string) (string, error) {
	d := strings.TrimSpace(tekst)
	if i := strings.Index(d, "://"); i >= 0 {
		d = d[i+3:]
	}
	if i := strings.IndexAny(d, "/?#"); i >= 0 {
		d = d[:i]
	}
	if host, _, err := net.SplitHostPort(d); err == nil {
		d = host
	}
	d = strings.TrimPrefix(d, "*.")
	d = strings.TrimSuffix(d, ".")
	if net.ParseIP(strings.Trim(d, "[]")) != nil {
		return "", ErrZlaDomena
	}
	d, err := idna.Lookup.ToASCII(d)
	if err != nil || len(d) > 253 || !strings.Contains(d, ".") {
		return "", ErrZlaDomena
	}
	for _, etykieta := range strings.Split(d, ".") {
		if etykieta == "" || len(etykieta) > 63 {
			return "", ErrZlaDomena
		}
	}
	// "com.pl" zablokowałoby pół internetu, więc nie przyjmujemy samych końcówek.
	if koncowka, icann := publicsuffix.PublicSuffix(d); icann && koncowka == d {
		return "", ErrZlaDomena
	}
	return d, nil
}
