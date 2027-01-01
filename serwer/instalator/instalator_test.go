package instalator

import (
	"bytes"
	"encoding/xml"
	"io"
	"strings"
	"testing"
)

const adres = "https://zatrzask.example.app/dns/abc_DEF-123"

func TestMobileconfig(t *testing.T) {
	a, err := Mobileconfig(adres)
	if err != nil || !strings.Contains(string(a), "<string>"+adres+"</string>") {
		t.Fatalf("%v\n%s", err, a)
	}
	// Bez tego macOS 26.1+ odrzuca profil z mylącym błędem „Nie można utworzyć usługi VPN”.
	if !strings.Contains(string(a), "<key>PayloadScope</key>\n\t<string>System</string>") {
		t.Error("profil nie jest systemowy")
	}
	d := xml.NewDecoder(bytes.NewReader(a))
	for {
		if _, err := d.Token(); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
	}
	b, _ := Mobileconfig(adres)
	c, _ := Mobileconfig(adres + "4")
	if !bytes.Equal(a, b) || bytes.Equal(a, c) {
		t.Error("ten sam adres powinien dawać ten sam profil")
	}
	for _, zly := range []string{"", "http://a.pl/dns/x", "https://a.pl/<b>", "https://a.pl/a&b", "https:///dns"} {
		if _, err := Mobileconfig(zly); err == nil {
			t.Errorf("przyjęto %q", zly)
		}
	}
}

func TestAdresWPliku(t *testing.T) {
	exe, err := Dolacz([]byte("MZ program"), adres)
	if err != nil {
		t.Fatal(err)
	}
	if a, err := Odczytaj(bytes.NewReader(exe), int64(len(exe))); err != nil || a != adres {
		t.Errorf("%q %v", a, err)
	}
	for _, zly := range [][]byte{nil, []byte("MZ"), []byte("MZ zwykły program bez adresu, dłuższy niż stopka"), exe[:len(exe)-1], []byte("\xff\xff\xff\xff" + znacznik)} {
		if a, err := Odczytaj(bytes.NewReader(zly), int64(len(zly))); err == nil {
			t.Errorf("odczytano %q", a)
		}
	}
}
