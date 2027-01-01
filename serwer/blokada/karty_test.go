package blokada

import (
	"encoding/hex"
	"errors"
	"testing"

	"github.com/piotrekpi/zatrzask/serwer/karta"
)

func TestKarta(t *testing.T) {
	katalog := t.TempDir()
	m := otworz(t, katalog)
	const uid = "04AABBCCDDEEFF"
	p, c := karta.Przyloz(karta.KluczFabryczny, uid, 1)
	if _, _, err := m.Przylozono(p, c); !errors.Is(err, ErrKartaFabryczna) {
		t.Errorf("karta fabryczna: %v", err)
	}
	if err := m.ZacznijDodawanieKarty(); err != nil {
		t.Fatal(err)
	}
	m = otworz(t, katalog) // restart w trakcie dodawania
	klucz, _ := hex.DecodeString(m.KluczNowejKarty())
	p, c = karta.Przyloz(klucz, uid, 5)
	if k, nowa, err := m.Przylozono(p, c); err != nil || !nowa || k.UID != uid || k.Klucz != "" {
		t.Fatalf("%+v %v %v", k, nowa, err)
	}
	if m.KluczNowejKarty() != "" || len(m.Karty()) != 1 || m.Karty()[0].Klucz != "" {
		t.Error("klucz dodanej karty jest nadal widoczny")
	}
	m = otworz(t, katalog)
	if _, _, err := m.Przylozono(p, c); !errors.Is(err, ErrZuzytyLink) {
		t.Errorf("skopiowany link po restarcie: %v", err)
	}
	p4, c4 := karta.Przyloz(klucz, uid, 4)
	if _, _, err := m.Przylozono(p4, c4); !errors.Is(err, ErrZuzytyLink) {
		t.Errorf("stary link: %v", err)
	}
	p9, c9 := karta.Przyloz(klucz, uid, 9)
	if _, nowa, err := m.Przylozono(p9, c9); err != nil || nowa {
		t.Errorf("kolejny odczyt: %v", err)
	}
	pi, ci := karta.Przyloz(klucz, "04000000000001", 99)
	if _, _, err := m.Przylozono(pi, ci); !errors.Is(err, ErrObcaKarta) {
		t.Errorf("inna karta z tym samym kluczem: %v", err)
	}

	// Klucz wygenerowany przed blokadą nie może posłużyć do obejścia jej w trakcie.
	m.ZacznijDodawanieKarty()
	drugi, _ := hex.DecodeString(m.KluczNowejKarty())
	m.Wlacz(Wybor{Telefon, "nauka"})
	p, c = karta.Przyloz(drugi, "04000000000002", 1)
	if _, _, err := m.Przylozono(p, c); err == nil {
		t.Error("dodano kartę w trakcie blokady")
	}
	if m.ZacznijDodawanieKarty() == nil || m.UsunKarte(m.Karty()[0].ID) == nil {
		t.Error("zmieniono karty w trakcie blokady")
	}
	m.Wylacz(Telefon)
	if err := m.UsunKarte(m.Karty()[0].ID); err != nil || len(m.Karty()) != 0 {
		t.Errorf("usuwanie: %v", err)
	}
}
