// Package karta sprawdza podpis SUN karty NTAG 424 DNA.
//
// Opis obliczeń: NXP AN12196, rozdziały 3.3 i 3.4.
package karta

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"strings"
)

var ErrPodpis = errors.New("podpis karty się nie zgadza")

// Odczyt to dane z jednego przyłożenia karty.
type Odczyt struct {
	UID     string
	Licznik uint32 // rośnie o 1 przy każdym odczycie
}

// KluczFabryczny mają nowe karty. Podpis nim zrobiony niczego nie dowodzi.
var KluczFabryczny = make([]byte, 16)

func NowyKlucz() []byte {
	k := make([]byte, 16)
	rand.Read(k)
	return k
}

// Sprawdz czyta zaszyfrowany numer i licznik (picc_data), a potem sprawdza podpis (cmac).
func Sprawdz(klucz []byte, piccHex, cmacHex string) (Odczyt, error) {
	picc, err1 := hex.DecodeString(piccHex)
	podpis, err2 := hex.DecodeString(cmacHex)
	if err1 != nil || err2 != nil || len(picc) != 16 || len(podpis) != 8 || len(klucz) != 16 {
		return Odczyt{}, ErrPodpis
	}
	b, err := aes.NewCipher(klucz)
	if err != nil {
		return Odczyt{}, err
	}
	jawne := make([]byte, 16)
	cipher.NewCBCDecrypter(b, make([]byte, 16)).CryptBlocks(jawne, picc)
	if jawne[0] != 0xC7 { // numer (7 bajtów) i licznik
		return Odczyt{}, ErrPodpis
	}
	uid, licznik := jawne[1:8], jawne[8:11]
	sv2 := append([]byte{0x3C, 0xC3, 0x00, 0x01, 0x00, 0x80}, jawne[1:11]...)
	sesja := cmac(klucz, sv2)
	// Karta podpisuje zwykle pusty tekst, a przy innym ustawieniu część linku przed podpisem.
	zgodny := 0
	for _, tekst := range []string{"", piccHex + "&cmac="} {
		pelny := cmac(sesja, []byte(tekst))
		krotki := make([]byte, 8)
		for i := range krotki {
			krotki[i] = pelny[2*i+1]
		}
		zgodny |= subtle.ConstantTimeCompare(krotki, podpis)
	}
	if zgodny != 1 {
		return Odczyt{}, ErrPodpis
	}
	return Odczyt{
		UID:     strings.ToUpper(hex.EncodeToString(uid)),
		Licznik: uint32(licznik[0]) | uint32(licznik[1])<<8 | uint32(licznik[2])<<16,
	}, nil
}

// cmac liczy AES-CMAC (RFC 4493). Klucz ma zawsze 16 bajtów.
func cmac(klucz, dane []byte) []byte {
	b, err := aes.NewCipher(klucz)
	if err != nil {
		panic(err)
	}
	k := make([]byte, 16)
	b.Encrypt(k, k)
	podwoj(k)
	ostatni := make([]byte, 16)
	n := max(0, (len(dane)-1)/16) * 16
	reszta := dane[n:]
	copy(ostatni, reszta)
	if len(reszta) < 16 {
		ostatni[len(reszta)] = 0x80
		podwoj(k)
	}
	x := make([]byte, 16)
	for i := 0; i < n; i += 16 {
		subtle.XORBytes(x, x, dane[i:i+16])
		b.Encrypt(x, x)
	}
	subtle.XORBytes(x, x, ostatni)
	subtle.XORBytes(x, x, k)
	b.Encrypt(x, x)
	return x
}

func podwoj(k []byte) {
	var przeniesienie byte
	for i := 15; i >= 0; i-- {
		nowe := k[i] >> 7
		k[i] = k[i]<<1 | przeniesienie
		przeniesienie = nowe
	}
	k[15] ^= 0x87 * przeniesienie
}

// Przyloz liczy to, co wysłałaby karta. Tylko do testów.
func Przyloz(klucz []byte, uid string, licznik uint32) (picc, podpis string) {
	u, err := hex.DecodeString(uid)
	if err != nil || len(u) != 7 {
		panic("zły numer karty")
	}
	jawne := make([]byte, 16)
	jawne[0] = 0xC7
	copy(jawne[1:], u)
	jawne[8], jawne[9], jawne[10] = byte(licznik), byte(licznik>>8), byte(licznik>>16)
	b, _ := aes.NewCipher(klucz)
	szyfr := make([]byte, 16)
	cipher.NewCBCEncrypter(b, make([]byte, 16)).CryptBlocks(szyfr, jawne)
	pelny := cmac(cmac(klucz, append([]byte{0x3C, 0xC3, 0x00, 0x01, 0x00, 0x80}, jawne[1:11]...)), nil)
	krotki := make([]byte, 8)
	for i := range krotki {
		krotki[i] = pelny[2*i+1]
	}
	return strings.ToUpper(hex.EncodeToString(szyfr)), strings.ToUpper(hex.EncodeToString(krotki))
}
