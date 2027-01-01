package blokada

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/piotrekpi/zatrzask/serwer/resolver"
)

const (
	maksDomen   = 1000
	maksProfili = 30
)

// BladFormularza ma treść, którą można pokazać użytkownikowi.
type BladFormularza struct{ Tresc string }

func (b BladFormularza) Error() string { return b.Tresc }

func zlyFormularz(format string, a ...any) error { return BladFormularza{fmt.Sprintf(format, a...)} }

func (p Profil) kopia() Profil {
	p.Uslugi, p.Domeny, p.Wyjatki = slices.Clone(p.Uslugi), slices.Clone(p.Domeny), slices.Clone(p.Wyjatki)
	return p
}

func (m *Magazyn) Profile() []Profil {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var w []Profil
	for _, p := range m.stan.Profile {
		w = append(w, p.kopia())
	}
	return w
}

// ZapiszProfil zmienia profil albo tworzy nowy, gdy ID jest puste. Zwraca ID.
// Profil trwającej blokady można tylko zaostrzyć.
func (m *Magazyn) ZapiszProfil(p Profil) (string, error) {
	p = p.kopia()
	p.Nazwa = strings.Join(strings.Fields(p.Nazwa), " ")
	if p.Nazwa == "" || utf8.RuneCountInString(p.Nazwa) > 40 {
		return "", zlyFormularz("Nazwa profilu musi mieć od 1 do 40 znaków.")
	}
	znane := m.uslugi.ID()
	p.Uslugi = slices.DeleteFunc(slices.Clone(znane), func(id string) bool { return !slices.Contains(p.Uslugi, id) })
	var err error
	if p.Domeny, err = uporzadkuj(p.Domeny); err != nil {
		return "", err
	}
	if p.Wyjatki, err = uporzadkuj(p.Wyjatki); err != nil {
		return "", err
	}

	err = m.zmien(func(s *stan) error {
		if slices.ContainsFunc(s.Profile, func(x Profil) bool { return x.ID != p.ID && strings.EqualFold(x.Nazwa, p.Nazwa) }) {
			return zlyFormularz("Profil o nazwie „%s” już istnieje.", p.Nazwa)
		}
		if p.ID == "" {
			if len(s.Profile) >= maksProfili {
				return zlyFormularz("Możesz mieć najwyżej %d profili.", maksProfili)
			}
			p.ID = nowyToken()[:10]
			s.Profile = append(s.Profile, p)
			return nil
		}
		i := slices.IndexFunc(s.Profile, func(x Profil) bool { return x.ID == p.ID })
		if i < 0 {
			return ErrNieznanyProfil
		}
		if s.uzywany(p.ID) {
			if err := m.tylkoOstrzej(s.Profile[i], p); err != nil {
				return err
			}
		}
		s.Profile[i] = p
		return nil
	})
	return p.ID, err
}

func (m *Magazyn) UsunProfil(id string) error {
	return m.zmien(func(s *stan) error {
		i := slices.IndexFunc(s.Profile, func(x Profil) bool { return x.ID == id })
		switch {
		case i < 0:
			return ErrNieznanyProfil
		case s.uzywany(id):
			return zlyFormularz("Tego profilu używa trwająca blokada.")
		case slices.ContainsFunc(s.Plany, func(p Plan) bool { return p.Profil == id }):
			return zlyFormularz("Tego profilu używa harmonogram.")
		case len(s.Profile) == 1:
			return zlyFormularz("Musi zostać co najmniej jeden profil.")
		}
		s.Profile = slices.Delete(s.Profile, i, i+1)
		return nil
	})
}

// Uzywany mówi, czy profilu używa trwająca blokada.
func (m *Magazyn) Uzywany(id string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.stan.uzywany(id)
}

func (s *stan) uzywany(id string) bool {
	return slices.ContainsFunc(s.Urzadzenia, func(u Urzadzenie) bool { return u.Blokada != nil && u.Blokada.Profil == id })
}

func (m *Magazyn) tylkoOstrzej(stary, nowy Profil) error {
	const wstep = "Trwa blokada z tym profilem. "
	if x := brakujace(stary.Uslugi, nowy.Uslugi); len(x) > 0 {
		var nazwy []string
		for _, u := range m.uslugi.Lista() {
			if slices.Contains(x, u.ID) {
				nazwy = append(nazwy, u.Nazwa)
			}
		}
		return zlyFormularz(wstep+"Nie można wyłączyć usług: %s.", strings.Join(nazwy, ", "))
	}
	if x := brakujace(stary.Domeny, nowy.Domeny); len(x) > 0 {
		return zlyFormularz(wstep+"Nie można usunąć domen: %s.", strings.Join(x, ", "))
	}
	if x := brakujace(nowy.Wyjatki, stary.Wyjatki); len(x) > 0 {
		return zlyFormularz(wstep+"Nie można dodać wyjątków: %s.", strings.Join(x, ", "))
	}
	return nil
}

// brakujace zwraca elementy listy a, których nie ma w b.
func brakujace(a, b []string) []string {
	return slices.DeleteFunc(slices.Clone(a), func(x string) bool { return slices.Contains(b, x) })
}

func uporzadkuj(domeny []string) ([]string, error) {
	wynik, zle := []string{}, []string{}
	for _, d := range domeny {
		if strings.TrimSpace(d) == "" {
			continue
		}
		n, err := resolver.NormalizujDomene(d)
		if errors.Is(err, resolver.ErrZlaDomena) {
			zle = append(zle, strings.TrimSpace(d))
		} else if !slices.Contains(wynik, n) {
			wynik = append(wynik, n)
		}
		if len(wynik)+len(zle) > maksDomen {
			return nil, zlyFormularz("Lista może mieć najwyżej %d domen.", maksDomen)
		}
	}
	if len(zle) > 0 {
		return nil, zlyFormularz("To nie są poprawne domeny: %s.", strings.Join(zle[:min(len(zle), 5)], ", "))
	}
	return wynik, nil
}
