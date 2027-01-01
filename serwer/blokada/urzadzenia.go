package blokada

import (
	"net/netip"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/piotrekpi/zatrzask/serwer/filtry"
)

const maksUrzadzen = 20

// Typ mówi, jakiego instalatora potrzebuje urządzenie.
type Typ struct{ ID, Nazwa string }

const (
	IOS     = "ios"
	MacOS   = "macos"
	Windows = "windows"
	Android = "android"
)

var Typy = []Typ{
	{IOS, "iPhone lub iPad"},
	{Android, "Telefon lub tablet z Androidem"},
	{MacOS, "Mac"},
	{Windows, "Komputer z Windows"},
}

func znanyTyp(id string) bool {
	return slices.ContainsFunc(Typy, func(t Typ) bool { return t.ID == id })
}

// Wybor to profil, którym ma być zablokowane urządzenie.
type Wybor struct{ Urzadzenie, Profil string }

func (m *Magazyn) Urzadzenie(id string) (Status, bool) {
	for _, s := range m.Statusy() {
		if s.ID == id {
			return s, true
		}
	}
	return Status{}, false
}

// DodajUrzadzenie nadaje nowemu urządzeniu własny tajny adres. Zwraca ID.
func (m *Magazyn) DodajUrzadzenie(nazwa, typ string) (string, error) {
	u := Urzadzenie{ID: nowyToken()[:10], Token: nowyToken(), Typ: typ}
	return u.ID, m.zmien(func(s *stan) (err error) {
		if !znanyTyp(typ) {
			return zlyFormularz("Wybierz rodzaj urządzenia.")
		}
		if len(s.Urzadzenia) >= maksUrzadzen {
			return zlyFormularz("Możesz mieć najwyżej %d urządzeń.", maksUrzadzen)
		}
		if u.Nazwa, err = s.nazwaUrzadzenia(u.ID, nazwa); err != nil {
			return err
		}
		u.Profil = s.Profile[0].ID
		s.Urzadzenia = append(s.Urzadzenia, u)
		return nil
	})
}

// ZmienUrzadzenie zmienia nazwę i adres IP w sieci domowej (używany tylko w trybie lokalnym).
func (m *Magazyn) ZmienUrzadzenie(id, nazwa, ip string) error {
	return m.zmien(func(s *stan) (err error) {
		u := s.urzadzenie(id)
		if u == nil {
			return ErrNieznaneUrzadzenie
		}
		if u.Nazwa, err = s.nazwaUrzadzenia(id, nazwa); err != nil {
			return err
		}
		if ip = strings.TrimSpace(ip); ip != "" {
			a, err := netip.ParseAddr(ip)
			if err != nil || !a.Is4() || !a.IsPrivate() {
				return zlyFormularz("Adres IP powinien wyglądać tak: 192.168.1.20.")
			}
			ip = a.String()
			for _, inne := range s.Urzadzenia {
				if inne.ID != id && inne.AdresIP == ip {
					return zlyFormularz("Ten adres IP ma już urządzenie „%s”.", inne.Nazwa)
				}
			}
		}
		if ip != u.AdresIP && u.Blokada != nil {
			return zlyFormularz("Adresu IP nie można zmienić, gdy trwa blokada tego urządzenia.")
		}
		u.AdresIP = ip
		return nil
	})
}

func (m *Magazyn) UsunUrzadzenie(id string) error {
	return m.zmien(func(s *stan) error {
		i := slices.IndexFunc(s.Urzadzenia, func(u Urzadzenie) bool { return u.ID == id })
		switch {
		case i < 0:
			return ErrNieznaneUrzadzenie
		case s.Urzadzenia[i].Blokada != nil:
			return zlyFormularz("Trwa blokada tego urządzenia, więc nie można go usunąć.")
		case len(s.Urzadzenia) == 1:
			return zlyFormularz("Musi zostać co najmniej jedno urządzenie.")
		}
		s.Urzadzenia = slices.Delete(s.Urzadzenia, i, i+1)
		return nil
	})
}

// PoIP rozpoznaje urządzenie w sieci domowej. Nieprzypisany adres traktujemy jak pierwszy telefon,
// o ile on sam nie ma wpisanego adresu.
func (m *Magazyn) PoIP(ip netip.Addr) string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, u := range m.stan.Urzadzenia {
		if u.AdresIP != "" && u.AdresIP == ip.String() {
			return u.ID
		}
	}
	if u := m.stan.urzadzenie(Telefon); u != nil && u.AdresIP == "" {
		return u.ID
	}
	return ""
}

func (s *stan) nazwaUrzadzenia(id, nazwa string) (string, error) {
	nazwa = strings.Join(strings.Fields(nazwa), " ")
	if nazwa == "" || utf8.RuneCountInString(nazwa) > 40 {
		return "", zlyFormularz("Nazwa urządzenia musi mieć od 1 do 40 znaków.")
	}
	for _, u := range s.Urzadzenia {
		if u.ID != id && strings.EqualFold(u.Nazwa, nazwa) {
			return "", zlyFormularz("Urządzenie o nazwie „%s” już istnieje.", nazwa)
		}
	}
	return nazwa, nil
}

// uzupelnij dopisuje pola, których nie było w starszych plikach stanu, i zastępuje usunięte profile.
func (s *stan) uzupelnij() {
	for i := range s.Urzadzenia {
		u := &s.Urzadzenia[i]
		if u.Typ == "" {
			u.Typ = IOS
			if u.ID == Mac {
				u.Typ = MacOS
			}
		}
		u.Filtry = slices.DeleteFunc(slices.Clone(u.Filtry), func(id string) bool { return !filtry.Znany(id) })
		if len(s.Profile) > 0 && !slices.ContainsFunc(s.Profile, func(p Profil) bool { return p.ID == u.Profil }) {
			u.Profil = s.Profile[0].ID
		}
	}
}
