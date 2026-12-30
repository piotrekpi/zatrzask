package resolver

import (
	"context"
	"net"
	"net/netip"

	"github.com/miekg/dns"
)

// Lokalny to zwykły DNS na czas testów w domowej sieci, bez HTTPS i tajnych adresów.
// Urządzenia rozpoznaje po adresie IP.
type Lokalny struct {
	DoH      *DoH
	ZnajdzID func(id string) (Urzadzenie, bool)
	Ten      string                  // ID komputera, na którym działa serwer
	Siec     func(netip.Addr) string // ID innego urządzenia w sieci; nil: inne nie dostaną odpowiedzi
}

func (l *Lokalny) ServeDNS(w dns.ResponseWriter, q *dns.Msg) {
	id := l.rozpoznaj(w.RemoteAddr())
	u, jest := l.ZnajdzID(id)
	if id == "" || !jest || !u.Pozwol() || q.Response || len(q.Question) != 1 {
		return // bez odpowiedzi, żeby obcy nie mieli z tego serwera pożytku
	}
	odp := l.DoH.odpowiedz(context.Background(), u.Blokada, q)
	if _, udp := w.RemoteAddr().(*net.UDPAddr); udp {
		rozmiar := dns.MinMsgSize
		if opt := q.IsEdns0(); opt != nil {
			rozmiar = min(max(int(opt.UDPSize()), dns.MinMsgSize), 1232)
		}
		odp.Truncate(rozmiar)
	}
	w.WriteMsg(odp)
}

func (l *Lokalny) rozpoznaj(zdalny net.Addr) string {
	z, ok := adresIP(zdalny)
	if !ok {
		return ""
	}
	if z.IsLoopback() || wlasnyAdres(z) {
		return l.Ten
	}
	if l.Siec != nil && (z.IsPrivate() || z.IsLinkLocalUnicast()) {
		return l.Siec(z)
	}
	return ""
}

func adresIP(a net.Addr) (netip.Addr, bool) {
	ap, err := netip.ParseAddrPort(a.String())
	return ap.Addr().Unmap(), err == nil
}

func wlasnyAdres(ip netip.Addr) bool {
	adresy, _ := net.InterfaceAddrs()
	for _, a := range adresy {
		if p, err := netip.ParsePrefix(a.String()); err == nil && p.Addr().Unmap() == ip {
			return true
		}
	}
	return false
}

// Uruchom nasłuchuje na UDP i TCP. Zwraca błąd od razu, jeśli port jest zajęty.
func (l *Lokalny) Uruchom(adres string) (zamknij func(), err error) {
	udp, err := net.ListenPacket("udp4", adres)
	if err != nil {
		return nil, err
	}
	tcp, err := net.Listen("tcp4", adres)
	if err != nil {
		udp.Close()
		return nil, err
	}
	u, t := &dns.Server{PacketConn: udp, Handler: l}, &dns.Server{Listener: tcp, Handler: l}
	go u.ActivateAndServe()
	go t.ActivateAndServe()
	return func() { udp.Close(); tcp.Close() }, nil
}
