// Package instalator przygotowuje to, co urządzenie pobiera, żeby używać tego serwera jako DNS.
package instalator

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/url"
	"text/template"
)

//go:embed zatrzask.mobileconfig
var wzorProfilu string

var profil = template.Must(template.New("").Parse(wzorProfilu))

// Mobileconfig zwraca profil DNS dla iPhone'a, iPada i Maca. Identyfikator jest stały, więc
// ponowna instalacja podmienia poprzedni profil, zamiast dodawać drugi.
func Mobileconfig(adres string) ([]byte, error) {
	if err := sprawdzAdres(adres); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	err := profil.Execute(&b, map[string]string{"Adres": adres, "UUID1": uuid("dns " + adres), "UUID2": uuid("profil " + adres)})
	return b.Bytes(), err
}

func uuid(z string) string {
	s := sha256.Sum256([]byte(z))
	s[6], s[8] = s[6]&0x0f|0x80, s[8]&0x3f|0x80 // wersja 8 (własny sposób tworzenia), RFC 9562
	return fmt.Sprintf("%X-%X-%X-%X-%X", s[:4], s[4:6], s[6:8], s[8:10], s[10:16])
}

// sprawdzAdres pilnuje też, żeby adres można było bez zmian wstawić do XML.
func sprawdzAdres(adres string) error {
	u, err := url.Parse(adres)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.RawQuery != "" || bytes.ContainsAny([]byte(adres), "<>&\"' ") {
		return errors.New("zły adres serwera DNS")
	}
	return nil
}

// Instalator dla Windows to jeden plik .exe z dopisanym na końcu tajnym adresem:
// program, adres, długość adresu (4 bajty), znacznik.
const znacznik = "ZATRZASK-ADRES-1"

func Dolacz(program []byte, adres string) ([]byte, error) {
	if err := sprawdzAdres(adres); err != nil {
		return nil, err
	}
	b := append(bytes.Clone(program), adres...)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(adres)))
	return append(b, znacznik...), nil
}

func Odczytaj(r io.ReaderAt, rozmiar int64) (string, error) {
	brak := errors.New("w tym pliku nie ma adresu serwera; pobierz instalator z panelu jeszcze raz")
	stopka := make([]byte, 4+len(znacznik))
	poczatek := rozmiar - int64(len(stopka))
	if poczatek < 0 {
		return "", brak
	}
	if _, err := r.ReadAt(stopka, poczatek); err != nil && err != io.EOF {
		return "", err
	}
	dlugosc := int64(binary.LittleEndian.Uint32(stopka))
	if string(stopka[4:]) != znacznik || dlugosc > 1000 || dlugosc > poczatek {
		return "", brak
	}
	adres := make([]byte, dlugosc)
	if _, err := r.ReadAt(adres, poczatek-dlugosc); err != nil {
		return "", err
	}
	return string(adres), sprawdzAdres(string(adres))
}
