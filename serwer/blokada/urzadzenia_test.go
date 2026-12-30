package blokada

import (
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKazdeUrzadzenieMaSwojeStrony(t *testing.T) {
	katalog := t.TempDir()
	m := otworz(t, katalog)
	pc, err := m.DodajUrzadzenie(" Stary  laptop ", Windows)
	if err != nil {
		t.Fatal(err)
	}
	tylkoX, _ := m.ZapiszProfil(Profil{Nazwa: "Tylko X", Uslugi: []string{"x"}})
	tylkoYT, _ := m.ZapiszProfil(Profil{Nazwa: "Tylko YouTube", Uslugi: []string{"youtube"}})
	if err := m.Wlacz(Wybor{Telefon, tylkoX}, Wybor{pc, tylkoYT}); err != nil {
		t.Fatal(err)
	}
	m = otworz(t, katalog)
	for _, p := range []struct {
		id, domena string
		chce       bool
	}{
		{Telefon, "x.com.", true}, {Telefon, "youtube.com.", false},
		{pc, "x.com.", false}, {pc, "youtube.com.", true},
		{Mac, "x.com.", false}, {Mac, "youtube.com.", false},
	} {
		if jest := blokuje(m, p.id, p.domena); jest != p.chce {
			t.Errorf("%s %s: %v", p.id, p.domena, jest)
		}
	}
	if s, _ := m.Urzadzenie(pc); s.Nazwa != "Stary laptop" || s.Profil != tylkoYT {
		t.Errorf("%+v", s)
	}
	m.Wylacz(Telefon)
	if blokuje(m, Telefon, "x.com.") || !blokuje(m, pc, "youtube.com.") {
		t.Error("wyłączenie na telefonie zmieniło komputer")
	}
}

func TestDodawanieIUsuwanieUrzadzen(t *testing.T) {
	m := otworz(t, t.TempDir())
	for _, z := range [][2]string{{"", IOS}, {"iphone", IOS}, {"Lodówka", "lodowka"}, {strings.Repeat("a", 41), IOS}} {
		if _, err := m.DodajUrzadzenie(z[0], z[1]); !errors.As(err, &BladFormularza{}) {
			t.Errorf("%v: %v", z, err)
		}
	}
	id, _ := m.DodajUrzadzenie("Pixel", Android)
	tok := token(m, id)
	m.Wlacz(Wybor{id, "nauka"})
	if err := m.UsunUrzadzenie(id); err == nil {
		t.Error("usunięto zablokowane urządzenie")
	}
	m.Wylacz(id)
	if err := m.UsunUrzadzenie(id); err != nil {
		t.Fatal(err)
	}
	if _, jest := m.Znajdz(tok); jest {
		t.Error("tajny adres usuniętego urządzenia nadal działa")
	}
	m.UsunUrzadzenie(Telefon)
	if err := m.UsunUrzadzenie(Mac); err == nil {
		t.Error("usunięto ostatnie urządzenie")
	}
}

func TestAdresyIP(t *testing.T) {
	m := otworz(t, t.TempDir())
	id, _ := m.DodajUrzadzenie("PC", Windows)
	a, b := netip.MustParseAddr("192.168.1.20"), netip.MustParseAddr("192.168.1.30")
	if m.PoIP(a) != Telefon {
		t.Error("nieprzypisany adres to telefon")
	}
	if err := m.ZmienUrzadzenie(id, "PC", " 192.168.1.20 "); err != nil || m.PoIP(a) != id || m.PoIP(b) != Telefon {
		t.Errorf("%v %q %q", err, m.PoIP(a), m.PoIP(b))
	}
	for _, zly := range []string{"abc", "8.8.8.8", "192.168.1.20"} {
		if err := m.ZmienUrzadzenie(Telefon, "iPhone", zly); err == nil {
			t.Errorf("przyjęto %q", zly)
		}
	}
	m.ZmienUrzadzenie(Telefon, "iPhone", "192.168.1.31")
	if m.PoIP(b) != "" {
		t.Error("obcy adres rozpoznany, choć telefon ma własny")
	}
	m.Wlacz(Wybor{id, "nauka"})
	if m.ZmienUrzadzenie(id, "PC", "") == nil || m.ZmienUrzadzenie(id, "Laptop", "192.168.1.20") != nil {
		t.Error("w trakcie blokady można zmienić nazwę, ale nie adres")
	}
}

func TestStaryPlikStanu(t *testing.T) {
	katalog := t.TempDir()
	stary := `{"wersja":1,"urzadzenia":[
		{"id":"telefon","nazwa":"iPhone","token":"` + strings.Repeat("a", 32) + `","blokada":{"profil":"noc","od":"2026-12-30T10:00:00Z"}},
		{"id":"mac","nazwa":"Mac","token":"` + strings.Repeat("b", 32) + `","blokada":null}],
		"profile":[{"id":"nauka","nazwa":"Nauka","uslugi":["x"],"domeny":[],"wyjatki":[]},{"id":"noc","nazwa":"Noc","uslugi":["youtube"],"domeny":[],"wyjatki":[]}]}`
	os.WriteFile(filepath.Join(katalog, "stan.json"), []byte(stary), 0o600)
	m := otworz(t, katalog)
	s := m.Statusy()
	if s[0].Typ != IOS || s[1].Typ != MacOS || s[1].Profil != "nauka" || !blokuje(m, Telefon, "youtube.com.") {
		t.Errorf("%+v", s)
	}
}

func TestUsunietyProfilUrzadzenia(t *testing.T) {
	m := otworz(t, t.TempDir())
	m.Wlacz(Wybor{Mac, "noc"})
	m.Wylacz(Mac)
	if err := m.UsunProfil("noc"); err != nil {
		t.Fatal(err)
	}
	if s, _ := m.Urzadzenie(Mac); s.Profil != "nauka" {
		t.Errorf("%+v", s)
	}
}
