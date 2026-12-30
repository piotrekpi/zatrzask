package blokada

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func uslugi(t *testing.T) *Uslugi {
	t.Helper()
	dane, err := os.ReadFile("../uslugi.json")
	if err != nil {
		t.Fatal(err)
	}
	u, err := WczytajUslugi(dane)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func otworz(t *testing.T, katalog string) *Magazyn {
	t.Helper()
	m, err := Otworz(katalog, uslugi(t), "zatrzask.example.app")
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func token(m *Magazyn, id string) string {
	for _, s := range m.Statusy() {
		if s.ID == id {
			return s.Token
		}
	}
	return ""
}

func blokuje(m *Magazyn, id, domena string) bool {
	u, _ := m.Znajdz(token(m, id))
	return u.Blokada.Blokuje(domena)
}

func TestBlokadaOsobnaIPrzezywaRestart(t *testing.T) {
	katalog := t.TempDir()
	m := otworz(t, katalog)
	if blokuje(m, Telefon, "tiktok.com.") {
		t.Fatal("nowy serwer nie powinien blokować")
	}
	if err := m.Wlacz(Wybor{Telefon, "nauka"}); err != nil {
		t.Fatal(err)
	}
	m2 := otworz(t, katalog) // jak po restarcie
	if token(m, Telefon) != token(m2, Telefon) || token(m2, Telefon) == token(m2, Mac) {
		t.Error("tajne adresy muszą być stałe i różne")
	}
	if !blokuje(m2, Telefon, "www.tiktok.com.") || !blokuje(m2, Telefon, "dns.google.") {
		t.Error("blokada nie przetrwała restartu")
	}
	if blokuje(m2, Mac, "www.tiktok.com.") {
		t.Error("blokada telefonu objęła Maca")
	}
	if err := m2.Wlacz(Wybor{Telefon, "noc"}); !errors.Is(err, ErrJuzZablokowane) {
		t.Errorf("zmiana profilu w trakcie blokady: %v", err)
	}
	if err := m2.Wylacz(Telefon); err != nil || blokuje(m2, Telefon, "tiktok.com.") {
		t.Errorf("wyłączenie: %v", err)
	}
}

func TestZleDane(t *testing.T) {
	m := otworz(t, t.TempDir())
	if err := m.Wlacz(Wybor{"lodowka", "nauka"}); !errors.Is(err, ErrNieznaneUrzadzenie) {
		t.Error(err)
	}
	if err := m.Wlacz(Wybor{Mac, "nic"}); !errors.Is(err, ErrNieznanyProfil) {
		t.Error(err)
	}
	for _, tok := range []string{"", "zly", strings.Repeat("A", 32)} {
		if _, jest := m.Znajdz(tok); jest {
			t.Errorf("przyjęto token %q", tok)
		}
	}
}

func TestUszkodzonyPlikNieWylaczaBlokady(t *testing.T) {
	for _, tresc := range []string{"", "{", "{}", `{"wersja":1,"urzadzenia":[]}`} {
		katalog := t.TempDir()
		os.WriteFile(filepath.Join(katalog, "stan.json"), []byte(tresc), 0o600)
		if _, err := Otworz(katalog, uslugi(t), ""); err == nil {
			t.Errorf("przyjęto uszkodzony plik %q", tresc)
		}
	}
}

func TestNieudanyZapisNieZmieniaStanu(t *testing.T) {
	katalog := t.TempDir()
	m := otworz(t, katalog)
	m.Wlacz(Wybor{Mac, "nauka"})
	os.RemoveAll(katalog)
	if err := m.Wylacz(Mac); err == nil || !blokuje(m, Mac, "x.com.") {
		t.Errorf("stan zmienił się mimo nieudanego zapisu: %v", err)
	}
}

func TestPlikUprawnieniaIWlasnyHost(t *testing.T) {
	katalog := t.TempDir()
	m := otworz(t, katalog)
	info, err := os.Stat(filepath.Join(katalog, "stan.json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("%v %v", info, err)
	}
	m.stan.Profile[0].Domeny = []string{"example.app"}
	m.przelicz()
	m.Wlacz(Wybor{Telefon, "nauka"})
	if blokuje(m, Telefon, "zatrzask.example.app.") || !blokuje(m, Telefon, "inne.example.app.") {
		t.Error("własny adres serwera musi zawsze działać")
	}
}

func TestListyUslug(t *testing.T) {
	m := otworz(t, t.TempDir())
	m.Wlacz(Wybor{Telefon, "nauka"})
	for _, d := range []string{"www.instagram.com.", "m.facebook.com.", "rr1---sn-abc.googlevideo.com.", "api.x.com.", "v16-webapp.tiktokcdn-eu.com."} {
		if !blokuje(m, Telefon, d) {
			t.Errorf("%s powinna być zablokowana", d)
		}
	}
	for _, d := range []string{"google.com.", "mail.google.com.", "www.googleapis.com.", "netflix.com.", "web.whatsapp.com.", "apple.com.", "github.com."} {
		if blokuje(m, Telefon, d) {
			t.Errorf("%s nie powinna być zablokowana", d)
		}
	}
}
