package blokada

import (
	"testing"

	"github.com/piotrekpi/zatrzask/serwer/filtry"
)

func TestFiltryUrzadzen(t *testing.T) {
	katalog := t.TempDir()
	m := otworz(t, katalog)
	podlacz := func(m *Magazyn) {
		m.Filtr = func(f, d string) bool {
			return f == filtry.Reklamy && (d == "ads.pl" || d == "zatrzask.example.app") || f == filtry.Dorosli && d == "xxx.com"
		}
	}
	podlacz(m)
	filtruje := func(m *Magazyn, id, d string) bool {
		u, _ := m.Znajdz(token(m, id))
		return u.Filtr != nil && u.Filtr(d, d)
	}
	if filtruje(m, Telefon, "ads.pl") {
		t.Error("filtry mają być na początku wyłączone")
	}
	if err := m.ZapiszFiltry(map[string][]string{Telefon: {"hazard", "reklamy", "reklamy", "zmyslony"}, Mac: {"dorosli"}}, nil); err != nil {
		t.Fatal(err)
	}
	m2 := otworz(t, katalog) // jak po restarcie
	podlacz(m2)
	s, _ := m2.Urzadzenie(Telefon)
	if len(s.Filtry) != 2 || s.Filtry[0] != "reklamy" || s.Filtry[1] != "hazard" {
		t.Errorf("zapisane filtry: %v", s.Filtry)
	}
	if !filtruje(m2, Telefon, "ads.pl") || filtruje(m2, Mac, "ads.pl") || !filtruje(m2, Mac, "xxx.com") || filtruje(m2, Telefon, "xxx.com") {
		t.Error("każde urządzenie ma mieć własne filtry")
	}
	if filtruje(m2, Telefon, "zatrzask.example.app") {
		t.Error("lista nie może zablokować własnego serwera")
	}
	tel, _ := m2.Znajdz(token(m2, Telefon))
	mac, _ := m2.Znajdz(token(m2, Mac))
	if tel.Bezpieczne || !mac.Bezpieczne {
		t.Error("bezpieczne wyszukiwanie należy tylko do filtra 18+")
	}
	oba := map[string][]string{Telefon: {"reklamy", "hazard"}, Mac: {"dorosli"}}
	if err := m2.ZapiszFiltry(oba, []string{"https://ads.pl/x"}); err != nil || filtruje(m2, Telefon, "ads.pl") {
		t.Errorf("wyjątek nie działa: %v", err)
	}
	if err := m2.ZapiszFiltry(oba, []string{"to nie domena"}); err == nil {
		t.Error("przyjęto złą domenę")
	}

	if err := m2.Wlacz(Wybor{Telefon, "nauka"}); err != nil {
		t.Fatal(err)
	}
	if m2.ZapiszFiltry(map[string][]string{Telefon: {"reklamy"}, Mac: {"dorosli"}}, []string{"ads.pl"}) == nil {
		t.Error("wyłączono filtr w trakcie blokady")
	}
	if m2.ZapiszFiltry(oba, []string{"ads.pl", "inna.pl"}) == nil {
		t.Error("dodano wyjątek w trakcie blokady")
	}
	if err := m2.ZapiszFiltry(map[string][]string{Telefon: {"reklamy", "dorosli", "hazard"}}, nil); err != nil {
		t.Errorf("zaostrzenie i zmiana wolnego urządzenia: %v", err)
	}
}
