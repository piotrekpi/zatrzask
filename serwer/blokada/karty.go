package blokada

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/piotrekpi/zatrzask/serwer/karta"
)

const maksKart = 5

var (
	ErrObcaKarta      = errors.New("nieznana karta")
	ErrZuzytyLink     = errors.New("ten odczyt karty był już użyty")
	ErrKartaFabryczna = errors.New("karta ma jeszcze klucz fabryczny")
)

type Karta struct {
	ID      string    `json:"id"`
	Nazwa   string    `json:"nazwa"`
	UID     string    `json:"uid"`
	Klucz   string    `json:"klucz,omitempty"`
	Prosta  string    `json:"prosta,omitempty"` // karta bez podpisu (NTAG215): skrót sekretu z jej stałego linku
	Licznik uint32    `json:"licznik"`          // ostatni przyjęty odczyt
	Dodano  time.Time `json:"dodano"`
}

// Karty zwraca sparowane karty bez kluczy: raz dodanego klucza nie da się już odczytać w panelu.
func (m *Magazyn) Karty() []Karta {
	m.mu.RLock()
	defer m.mu.RUnlock()
	k := slices.Clone(m.stan.Karty)
	for i := range k {
		k[i].Klucz = ""
	}
	return k
}

// SekretNowejProstej zwraca sekret do linku karty NTAG215, która czeka na pierwsze przyłożenie, albo "".
func (m *Magazyn) SekretNowejProstej() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.stan.NowaProsta
}

// KluczNowejKarty zwraca klucz karty, która czeka na pierwsze przyłożenie, albo "".
func (m *Magazyn) KluczNowejKarty() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.stan.NowaKarta
}

func (m *Magazyn) ZacznijDodawanieKarty(prosta bool) error {
	return m.zmien(func(s *stan) error {
		switch {
		case s.trwaBlokada():
			return zlyFormularz("Trwa blokada, więc nie można teraz dodać karty.")
		case len(s.Karty) >= maksKart:
			return zlyFormularz("Możesz mieć najwyżej %d kart.", maksKart)
		}
		if s.NowaKarta != "" || s.NowaProsta != "" {
			return nil // dokończ albo przerwij rozpoczęte dodawanie
		}
		if prosta {
			s.NowaProsta = nowyToken()
		} else {
			s.NowaKarta = fmt.Sprintf("%X", karta.NowyKlucz())
		}
		return nil
	})
}

func (m *Magazyn) AnulujDodawanieKarty() error {
	return m.zmien(func(s *stan) error { s.NowaKarta, s.NowaProsta = "", ""; return nil })
}

func (m *Magazyn) UsunKarte(id string) error {
	return m.zmien(func(s *stan) error {
		if s.trwaBlokada() {
			return zlyFormularz("Trwa blokada, więc nie można usunąć karty.")
		}
		s.Karty = slices.DeleteFunc(slices.Clone(s.Karty), func(k Karta) bool { return k.ID == id })
		return nil
	})
}

// Przylozono sprawdza link z karty i zużywa go: ten sam ani starszy odczyt drugi raz nie zadziała.
// Pierwszy poprawny odczyt z nowym kluczem dodaje kartę.
func (m *Magazyn) Przylozono(picc, podpis string) (k Karta, nowa bool, err error) {
	err = m.zmien(func(s *stan) error {
		s.Karty = slices.Clone(s.Karty)
		for i := range s.Karty {
			if s.Karty[i].Prosta != "" {
				continue
			}
			klucz, _ := hex.DecodeString(s.Karty[i].Klucz)
			o, err := karta.Sprawdz(klucz, picc, podpis)
			if err != nil || o.UID != s.Karty[i].UID {
				continue
			}
			if o.Licznik <= s.Karty[i].Licznik {
				return ErrZuzytyLink
			}
			s.Karty[i].Licznik = o.Licznik
			k = s.Karty[i]
			return nil
		}
		if klucz, _ := hex.DecodeString(s.NowaKarta); len(klucz) == 16 {
			if o, err := karta.Sprawdz(klucz, picc, podpis); err == nil {
				if s.trwaBlokada() {
					return zlyFormularz("Trwa blokada, więc nie można teraz dodać karty.")
				}
				k = Karta{ID: nowyToken()[:10], Nazwa: fmt.Sprintf("Karta %s", o.UID[len(o.UID)-4:]), UID: o.UID,
					Klucz: s.NowaKarta, Licznik: o.Licznik, Dodano: time.Now().UTC().Truncate(time.Second)}
				s.Karty = append(slices.DeleteFunc(s.Karty, func(x Karta) bool { return x.UID == o.UID || x.Prosta != "" }), k) // karta z podpisem zastępuje proste
				s.NowaKarta, nowa = "", true
				return nil
			}
		}
		if _, err := karta.Sprawdz(karta.KluczFabryczny, picc, podpis); err == nil {
			return ErrKartaFabryczna
		}
		return ErrObcaKarta
	})
	k.Klucz = ""
	return k, nowa, err
}

// PrzylozonoProsta sprawdza stały link karty bez podpisu. Kto go skopiuje, odblokuje bez karty.
// Pierwsze otwarcie nowego linku dodaje kartę.
func (m *Magazyn) PrzylozonoProsta(sekret string) (nowa bool, err error) {
	skrot := skrotSekretu(sekret)
	m.mu.RLock()
	znana := slices.ContainsFunc(m.stan.Karty, func(k Karta) bool {
		return k.Prosta != "" && subtle.ConstantTimeCompare([]byte(k.Prosta), []byte(skrot)) == 1
	})
	m.mu.RUnlock()
	if znana {
		return false, nil
	}
	err = m.zmien(func(s *stan) error {
		if s.NowaProsta == "" || subtle.ConstantTimeCompare([]byte(skrotSekretu(s.NowaProsta)), []byte(skrot)) != 1 {
			return ErrObcaKarta
		}
		if s.trwaBlokada() {
			return zlyFormularz("Trwa blokada, więc nie można teraz dodać karty.")
		}
		s.Karty = append(slices.Clone(s.Karty), Karta{ID: nowyToken()[:10], Nazwa: "Karta NTAG215", Prosta: skrot,
			Dodano: time.Now().UTC().Truncate(time.Second)})
		s.NowaProsta = ""
		return nil
	})
	return err == nil, err
}

func skrotSekretu(sekret string) string {
	s := sha256.Sum256([]byte(sekret))
	return hex.EncodeToString(s[:])
}

func (s *stan) trwaBlokada() bool {
	return slices.ContainsFunc(s.Urzadzenia, func(u Urzadzenie) bool { return u.Blokada != nil })
}
