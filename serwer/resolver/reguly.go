package resolver

import "strings"

// Reguly to gotowy do użycia zestaw blokowanych domen i wyjątków.
// Każda domena obejmuje też wszystkie swoje subdomeny.
type Reguly struct {
	blokowane map[string]struct{}
	wyjatki   map[string]struct{}
}

func NoweReguly(blokowane, wyjatki []string) *Reguly {
	return &Reguly{blokowane: zbior(blokowane), wyjatki: zbior(wyjatki)}
}

// Blokuje sprawdza nazwę od najdłuższej do najkrótszej końcówki. Wygrywa reguła
// dokładniejsza, a przy remisie wyjątek.
func (r *Reguly) Blokuje(nazwa string) bool {
	if r == nil {
		return false
	}
	nazwa = strings.ToLower(strings.TrimSuffix(nazwa, "."))
	for nazwa != "" {
		if _, jest := r.wyjatki[nazwa]; jest {
			return false
		}
		if _, jest := r.blokowane[nazwa]; jest {
			return true
		}
		_, reszta, jest := strings.Cut(nazwa, ".")
		if !jest {
			break
		}
		nazwa = reszta
	}
	return false
}

func zbior(lista []string) map[string]struct{} {
	z := make(map[string]struct{}, len(lista))
	for _, e := range lista {
		z[e] = struct{}{}
	}
	return z
}
