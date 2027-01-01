package blokada

import (
	"slices"
	"strings"

	"github.com/piotrekpi/zatrzask/serwer/filtry"
	"github.com/piotrekpi/zatrzask/serwer/resolver"
)

// dlaResolvera wymaga trzymania blokady m.mu.
func (m *Magazyn) dlaResolvera(u Urzadzenie) resolver.Urzadzenie {
	r := resolver.Urzadzenie{Blokada: m.reguly[u.ID], Pozwol: m.limity[u.ID].Allow}
	if len(u.Filtry) == 0 || m.Filtr == nil {
		return r
	}
	wybrane, wyjatki, sprawdz := u.Filtry, m.wyjatkiFiltrow, m.Filtr
	r.Bezpieczne = slices.Contains(wybrane, filtry.Dorosli)
	r.Filtr = func(pytana, cel string) bool {
		if wyjatki.Blokuje(pytana) || wyjatki.Blokuje(cel) {
			return false
		}
		return slices.ContainsFunc(wybrane, func(f string) bool { return sprawdz(f, cel) })
	}
	return r
}

func (m *Magazyn) WyjatkiFiltrow() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return slices.Clone(m.stan.WyjatkiFiltrow)
}

// ZapiszFiltry ustawia filtry wszystkich urządzeń (ID urządzenia -> ID filtrów) i wspólne wyjątki.
// W trakcie blokady można je tylko zaostrzyć.
func (m *Magazyn) ZapiszFiltry(wybor map[string][]string, wyjatki []string) error {
	wyjatki, err := uporzadkuj(wyjatki)
	if err != nil {
		return err
	}
	return m.zmien(func(s *stan) error {
		trwa := false
		for i := range s.Urzadzenia {
			u := &s.Urzadzenia[i]
			nowe := []string{}
			for _, f := range filtry.Wszystkie { // stała kolejność, bez nieznanych i powtórzonych
				if slices.Contains(wybor[u.ID], f.ID) {
					nowe = append(nowe, f.ID)
				}
			}
			if u.Blokada != nil {
				trwa = true
				if len(brakujace(u.Filtry, nowe)) > 0 {
					return zlyFormularz("Trwa blokada na: %s. Nie można tam wyłączyć filtrów.", u.Nazwa)
				}
			}
			u.Filtry = nowe
		}
		if x := brakujace(wyjatki, s.WyjatkiFiltrow); trwa && len(x) > 0 {
			return zlyFormularz("Trwa blokada, więc nie można dodać wyjątków: %s.", strings.Join(x, ", "))
		}
		s.WyjatkiFiltrow = wyjatki
		return nil
	})
}
