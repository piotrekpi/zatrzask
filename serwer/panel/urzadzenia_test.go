package panel

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/piotrekpi/zatrzask/serwer/instalator"
)

func publiczny(t *testing.T) *klient {
	k := nowy(t, false)
	exe := filepath.Join(t.TempDir(), "program.exe")
	os.WriteFile(exe, []byte("MZ program"), 0o600)
	skrot, _ := bcrypt.GenerateFromPassword([]byte("dobre-haslo"), bcrypt.MinCost)
	h, err := (&Panel{Magazyn: k.m, Uslugi: k.u, Skrot: skrot, Adres: "https://z.example.app", Windows: exe}).Handler()
	if err != nil {
		t.Fatal(err)
	}
	k.h = h
	k.zaloguj()
	return k
}

// dodaj tworzy urządzenie i zwraca jego ID, tajny adres i ścieżkę strony instalacji.
func (k *klient) dodaj(nazwa, typ string) (id, adres, link string) {
	k.t.Helper()
	w := k.wyslij("POST", "/urzadzenia/nowe", url.Values{"nazwa": {nazwa}, "typ": {typ}})
	id = strings.TrimPrefix(w.Header().Get("Location"), "/urzadzenia/")
	s, jest := k.m.Urzadzenie(id)
	if w.Code != 303 || !jest {
		k.t.Fatalf("dodanie: %d", w.Code)
	}
	strona := k.wyslij("GET", "/urzadzenia/"+id, nil).Body.String()
	link = regexp.MustCompile(`https://z\.example\.app(/instaluj/[\w-]{32})"`).FindStringSubmatch(strona)[1]
	if strings.Contains(strona, s.Token) {
		k.t.Error("strona urządzenia nie musi pokazywać tajnego adresu")
	}
	return id, "https://z.example.app/dns/" + s.Token, link
}

func TestInstalatory(t *testing.T) {
	k := publiczny(t)
	typy := map[string]string{"ios": plikApple, "macos": plikApple, "windows": plikWindows, "android": ""}
	for typ, plik := range typy {
		_, adres, link := k.dodaj("Nowe "+typ, typ)
		sesja := k.ciasteczko
		k.ciasteczko = nil // urządzenie nie jest zalogowane do panelu
		strona := k.wyslij("GET", link, nil)
		if strona.Code != 200 {
			t.Fatalf("%s: strona %d", typ, strona.Code)
		}
		if plik == "" {
			if !strings.Contains(strona.Body.String(), adres) {
				t.Error("Android: brak adresu do skopiowania")
			}
		} else {
			if !strings.Contains(strona.Body.String(), link+"/"+plik) {
				t.Errorf("%s: brak odnośnika do pliku", typ)
			}
			w := k.wyslij("GET", link+"/"+plik, nil)
			tresc := w.Body.Bytes()
			jest := strings.Contains(string(tresc), "<string>"+adres+"</string>")
			if typ == "windows" {
				a, _ := instalator.Odczytaj(bytes.NewReader(tresc), int64(len(tresc)))
				jest = a == adres && bytes.HasPrefix(tresc, []byte("MZ program"))
			} else if w.Header().Get("Content-Type") != "application/x-apple-aspen-config" {
				t.Errorf("%s: zły typ pliku", typ)
			}
			if w.Code != 200 || !jest {
				t.Errorf("%s: plik %d bez właściwego adresu", typ, w.Code)
			}
		}
		for _, inny := range []string{plikApple, plikWindows, "inny"} {
			if inny != plik && k.wyslij("GET", link+"/"+inny, nil).Code != 404 {
				t.Errorf("%s: dostępny plik %s", typ, inny)
			}
		}
		k.ciasteczko = sesja
	}
	k.ciasteczko = nil
	for _, s := range []string{"/instaluj/zgaduje", "/instaluj/zgaduje/" + plikApple} {
		if k.wyslij("GET", s, nil).Code != 404 {
			t.Errorf("zły kod przyjęty: %s", s)
		}
	}
}

func TestUsunieteUrzadzenieNieMaInstalatora(t *testing.T) {
	k := publiczny(t)
	id, _, link := k.dodaj("Pixel", "android")
	k.wyslij("POST", "/blokada", url.Values{"urzadzenie": {id}, "profil-" + id: {"noc"}})
	if k.wyslij("POST", "/urzadzenia/"+id+"/usun", nil).Code != 400 {
		t.Error("usunięto zablokowane urządzenie")
	}
	k.m.Wylacz(id)
	if k.wyslij("POST", "/urzadzenia/"+id+"/usun", nil).Code != 303 || k.wyslij("GET", link, nil).Code != 404 {
		t.Error("link do usuniętego urządzenia nadal działa")
	}
}

func TestFormularzUrzadzenia(t *testing.T) {
	k := publiczny(t)
	if w := k.wyslij("POST", "/urzadzenia/nowe", url.Values{"nazwa": {"<b>"}, "typ": {"lodowka"}}); w.Code != 400 || strings.Contains(w.Body.String(), "<b>") {
		t.Errorf("zły rodzaj: %d", w.Code)
	}
	// Publiczny serwer nie rozpoznaje urządzeń po IP, więc ignoruje to pole.
	if w := k.wyslij("POST", "/urzadzenia/mac", url.Values{"nazwa": {"MacBook"}, "adres_ip": {"192.168.1.5"}}); w.Code != 303 {
		t.Errorf("zmiana nazwy: %d", w.Code)
	}
	if s, _ := k.m.Urzadzenie("mac"); s.Nazwa != "MacBook" || s.AdresIP != "" {
		t.Errorf("%+v", s)
	}
	if k.wyslij("GET", "/urzadzenia/nie-ma", nil).Code != 404 {
		t.Error("nieznane urządzenie")
	}
}

func TestFalszywyAdresNieOmijaLimituLogowania(t *testing.T) {
	k := publiczny(t)
	k.ciasteczko = nil
	przyjete := 0
	for i := range 60 {
		w := k.wyslij("POST", "/logowanie", url.Values{"haslo": {"zle"}}, "X-Real-IP", fmt.Sprint("10.0.0.", i))
		if w.Code == 401 {
			przyjete++
		}
	}
	if przyjete > 35 {
		t.Errorf("sprawdzono %d haseł z różnych adresów", przyjete)
	}
}
