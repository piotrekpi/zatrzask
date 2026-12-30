package blokada

import (
	"slices"
	"testing"
)

func pierwszy(m *Magazyn) Profil { return m.Profile()[0] } // "nauka"

func TestProfilBezBlokady(t *testing.T) {
	katalog := t.TempDir()
	m := otworz(t, katalog)
	id, err := m.ZapiszProfil(Profil{
		Nazwa: "  Egzamin  sesja ", Uslugi: []string{"youtube", "nieznana"},
		Domeny: []string{"https://www.Reddit.com/r/x", "", "www.reddit.com"}, Wyjatki: []string{"music.youtube.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	m = otworz(t, katalog)
	p := m.Profile()[2]
	if p.ID != id || p.Nazwa != "Egzamin sesja" || !slices.Equal(p.Uslugi, []string{"youtube"}) || !slices.Equal(p.Domeny, []string{"www.reddit.com"}) {
		t.Errorf("%+v", p)
	}
	if err := m.Wlacz(Wybor{Telefon, id}, Wybor{Mac, id}); err != nil {
		t.Fatal(err)
	}
	for d, chce := range map[string]bool{"www.reddit.com.": true, "m.youtube.com.": true, "music.youtube.com.": false, "tiktok.com.": false} {
		if blokuje(m, Telefon, d) != chce || blokuje(m, Mac, d) != chce {
			t.Errorf("%s: oczekiwano %v", d, chce)
		}
	}
	for _, zly := range []Profil{
		{Nazwa: " "}, {Nazwa: "NAUKA"}, {Nazwa: "a", Domeny: []string{"com"}}, {Nazwa: "a", Wyjatki: []string{"1.2.3.4"}}, {ID: "brak", Nazwa: "a"},
	} {
		if _, err := m.ZapiszProfil(zly); err == nil {
			t.Errorf("przyjęto %+v", zly)
		}
	}
}

func TestAktywnyProfilMoznaTylkoZaostrzyc(t *testing.T) {
	m := otworz(t, t.TempDir())
	p := pierwszy(m)
	p.Uslugi, p.Domeny, p.Wyjatki = []string{"x"}, []string{"reddit.com"}, []string{"old.reddit.com"}
	if _, err := m.ZapiszProfil(p); err != nil {
		t.Fatal(err)
	}
	m.Wlacz(Wybor{Telefon, p.ID})

	for nazwa, zmien := range map[string]func(*Profil){
		"wyłączenie usługi": func(p *Profil) { p.Uslugi = nil },
		"usunięcie domeny":  func(p *Profil) { p.Domeny = nil },
		"nowy wyjątek":      func(p *Profil) { p.Wyjatki = append(p.Wyjatki, "x.com") },
	} {
		q := pierwszy(m)
		zmien(&q)
		if _, err := m.ZapiszProfil(q); err == nil {
			t.Errorf("%s: dozwolone podczas blokady", nazwa)
		}
	}
	if m.UsunProfil(p.ID) == nil {
		t.Error("usunięto aktywny profil")
	}
	q := pierwszy(m)
	q.Uslugi, q.Domeny, q.Wyjatki = append(q.Uslugi, "tiktok"), append(q.Domeny, "wykop.pl"), nil
	if _, err := m.ZapiszProfil(q); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"tiktok.com.", "wykop.pl.", "old.reddit.com."} {
		if !blokuje(m, Telefon, d) {
			t.Errorf("zaostrzenie nie objęło %s", d)
		}
	}
	m.Wylacz(Telefon)
	if err := m.UsunProfil(p.ID); err != nil {
		t.Error(err)
	}
	if m.UsunProfil(pierwszy(m).ID) == nil {
		t.Error("usunięto ostatni profil")
	}
}

func TestWlaczWszystkoAlboNic(t *testing.T) {
	m := otworz(t, t.TempDir())
	m.Wlacz(Wybor{Mac, "nauka"})
	if m.Wlacz(Wybor{Telefon, "noc"}, Wybor{Mac, "noc"}) == nil || blokuje(m, Telefon, "x.com.") {
		t.Error("częściowo włączona blokada")
	}
	if m.Wlacz() == nil {
		t.Error("włączono blokadę bez urządzeń")
	}
}
