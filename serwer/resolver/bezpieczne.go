package resolver

import (
	"context"
	"strings"

	"github.com/miekg/dns"
)

// bezpiecznyAdres zwraca serwer, który wyszukiwarka udostępnia do wymuszenia bezpiecznego wyszukiwania.
//
//	Google:     https://support.google.com/websearch/answer/186669
//	Bing:       strict.bing.com
//	DuckDuckGo: safe.duckduckgo.com
func bezpiecznyAdres(nazwa string) string {
	n := strings.ToLower(strings.TrimSuffix(nazwa, "."))
	switch n {
	case "www.bing.com", "bing.com":
		return "strict.bing.com."
	case "duckduckgo.com", "www.duckduckgo.com", "start.duckduckgo.com":
		return "safe.duckduckgo.com."
	}
	// www.google.com, www.google.pl, www.google.co.uk
	if k, jest := strings.CutPrefix(n, "www.google."); jest {
		if a, b, dwie := strings.Cut(k, "."); k == "com" || !dwie && len(k) == 2 || (a == "co" || a == "com") && len(b) == 2 {
			return "forcesafesearch.google.com."
		}
	}
	return ""
}

// bezpieczna odpowiada adresem bezpiecznego serwera wyszukiwarki zamiast zwykłego.
func (d *DoH) bezpieczna(ctx context.Context, pytanie *dns.Msg, cel string) (*dns.Msg, error) {
	q := pytanie.Question[0]
	if q.Qtype != dns.TypeA && q.Qtype != dns.TypeAAAA {
		return pusta(pytanie), nil // rekord HTTPS mógłby wskazać zwykły serwer
	}
	p := pytanie.Copy()
	p.Question[0].Name = cel
	odp, err := d.Zewnetrzny.Zapytaj(ctx, p)
	if err != nil {
		return nil, err
	}
	m := pusta(pytanie)
	m.Rcode, m.Ns = odp.Rcode, odp.Ns
	m.Answer = append([]dns.RR{&dns.CNAME{
		Hdr:    dns.RR_Header{Name: q.Name, Rrtype: dns.TypeCNAME, Class: dns.ClassINET, Ttl: ttlObserwowane},
		Target: cel,
	}}, odp.Answer...)
	SkrocTTL(m, ttlObserwowane)
	return m, nil
}
