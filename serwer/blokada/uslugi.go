package blokada

import (
	"encoding/json"
	"fmt"

	"github.com/piotrekpi/zatrzask/serwer/resolver"
)

type Usluga struct {
	ID        string   `json:"id"`
	Nazwa     string   `json:"nazwa"`
	Kategoria string   `json:"kategoria"`
	Domyslna  bool     `json:"domyslna"` // w profilach tworzonych przy pierwszym uruchomieniu
	Uwaga     string   `json:"uwaga"`
	Domeny    []string `json:"domeny"`
}

// Uslugi to zawartość pliku uslugi.json.
type Uslugi struct {
	lista    []Usluga
	obejscia []string
}

func WczytajUslugi(dane []byte) (*Uslugi, error) {
	var plik struct {
		Uslugi   []Usluga `json:"uslugi"`
		Obejscia struct {
			Domeny []string `json:"domeny"`
		} `json:"obejscia"`
	}
	if err := json.Unmarshal(dane, &plik); err != nil {
		return nil, fmt.Errorf("uslugi.json: %w", err)
	}
	id := map[string]bool{}
	for _, u := range plik.Uslugi {
		if u.ID == "" || u.Nazwa == "" || u.Kategoria == "" || len(u.Domeny) == 0 || id[u.ID] {
			return nil, fmt.Errorf("uslugi.json: niepełna lub powtórzona usługa %q", u.ID)
		}
		id[u.ID] = true
		if err := sprawdzDomeny(u.Domeny); err != nil {
			return nil, err
		}
	}
	if err := sprawdzDomeny(plik.Obejscia.Domeny); err != nil {
		return nil, err
	}
	return &Uslugi{lista: plik.Uslugi, obejscia: plik.Obejscia.Domeny}, nil
}

func sprawdzDomeny(domeny []string) error {
	for _, d := range domeny {
		if n, err := resolver.NormalizujDomene(d); err != nil || n != d {
			return fmt.Errorf("uslugi.json: zła domena %q", d)
		}
	}
	return nil
}

func (u *Uslugi) ID() []string {
	var id []string
	for _, x := range u.lista {
		id = append(id, x.ID)
	}
	return id
}

func (u *Uslugi) Domyslne() []string {
	var id []string
	for _, x := range u.lista {
		if x.Domyslna {
			id = append(id, x.ID)
		}
	}
	return id
}

// Lista zwraca usługi w kolejności z pliku.
func (u *Uslugi) Lista() []Usluga { return u.lista }

func (u *Uslugi) Obejscia() []string { return u.obejscia }

// Domeny zwraca nową listę domen wybranych usług.
func (u *Uslugi) Domeny(id []string) []string {
	var d []string
	for _, x := range u.lista {
		for _, szukane := range id {
			if x.ID == szukane {
				d = append(d, x.Domeny...)
			}
		}
	}
	return d
}
