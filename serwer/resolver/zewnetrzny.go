package resolver

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/miekg/dns"
)

const typDNS = "application/dns-message"

// ErrOdmowa: serwer działa, ale na to pytanie odpowiedział błędem.
var ErrOdmowa = errors.New("zewnętrzny DNS odpowiedział błędem")

// Zewnetrzny przekazuje zapytania do publicznych resolverów, po kolei, aż któryś odpowie.
type Zewnetrzny struct {
	Adresy []string
	Klient *http.Client
}

func NowyZewnetrzny(adresy []string) *Zewnetrzny {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.MaxIdleConnsPerHost = 16
	t.ForceAttemptHTTP2 = true
	return &Zewnetrzny{Adresy: adresy, Klient: &http.Client{Transport: t, Timeout: 3 * time.Second}}
}

func (z *Zewnetrzny) Zapytaj(ctx context.Context, pytanie *dns.Msg) (*dns.Msg, error) {
	q := pytanie.Copy()
	q.Id = 0
	usunDaneKlienta(q)
	dane, err := q.Pack()
	if err != nil {
		return nil, err
	}
	bledy := []error{errors.New("brak odpowiedzi z zewnętrznego DNS")}
	for _, adres := range z.Adresy {
		odp, err := z.jeden(ctx, adres, dane, q.Question[0])
		if err == nil {
			odp.Id = pytanie.Id
			return odp, nil
		}
		bledy = append(bledy, err)
		if ctx.Err() != nil {
			break
		}
	}
	return nil, errors.Join(bledy...)
}

func (z *Zewnetrzny) jeden(ctx context.Context, adres string, dane []byte, pytanie dns.Question) (*dns.Msg, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, adres, bytes.NewReader(dane))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", typDNS)
	req.Header.Set("Accept", typDNS)
	resp, err := z.Klient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("zewnętrzny DNS: status %d", resp.StatusCode)
	}
	tresc, err := io.ReadAll(io.LimitReader(resp.Body, dns.MaxMsgSize+1))
	if err != nil {
		return nil, err
	}
	odp := new(dns.Msg)
	if err := odp.Unpack(tresc); err != nil {
		return nil, err
	}
	if !odp.Response || len(odp.Question) != 1 || odp.Question[0].Qtype != pytanie.Qtype ||
		odp.Question[0].Qclass != pytanie.Qclass || !strings.EqualFold(odp.Question[0].Name, pytanie.Name) {
		return nil, errors.New("zewnętrzny DNS: odpowiedź nie pasuje do pytania")
	}
	if odp.Rcode == dns.RcodeServerFailure || odp.Rcode == dns.RcodeRefused {
		return nil, fmt.Errorf("%w: %s", ErrOdmowa, dns.RcodeToString[odp.Rcode])
	}
	return odp, nil
}

// usunDaneKlienta usuwa opcje EDNS, które mogłyby zdradzić sieć urządzenia (ECS, cookies).
func usunDaneKlienta(m *dns.Msg) {
	if opt := m.IsEdns0(); opt != nil {
		opt.Option = nil
	}
}
