package panel

import (
	"encoding/hex"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/piotrekpi/zatrzask/serwer/blokada"
	"github.com/piotrekpi/zatrzask/serwer/karta"
)

func TestOdblokowanieKarta(t *testing.T) {
	k := nowy(t, false)
	if w := k.wyslij("POST", "/karty/dodaj", nil); w.Header().Get("Location") != "/logowanie" {
		t.Fatal("dodanie karty bez logowania")
	}
	k.zaloguj()
	k.wyslij("POST", "/karty/dodaj", nil)
	kluczHex := k.m.KluczNowejKarty()
	if !strings.Contains(k.wyslij("GET", "/karty", nil).Body.String(), kluczHex) || len(kluczHex) != 32 {
		t.Fatal("panel nie pokazuje klucza")
	}
	k.ciasteczko = nil // dalej bez logowania, tylko karta
	klucz, _ := hex.DecodeString(kluczHex)
	link := func(n uint32) string {
		p, c := karta.Przyloz(klucz, "04AABBCCDDEEFF", n)
		return "/karta?picc_data=" + p + "&cmac=" + c
	}
	if w := k.wyslij("GET", link(3), nil); w.Code != 200 || !strings.Contains(w.Body.String(), "Karta dodana") {
		t.Fatalf("parowanie: %d", w.Code)
	}
	k.m.Wlacz(blokada.Wybor{Urzadzenie: "telefon", Profil: "nauka"}, blokada.Wybor{Urzadzenie: "mac", Profil: "noc"})
	zablokowany := func(id string) bool { s, _ := k.m.Urzadzenie(id); return s.Blokada != nil }
	for _, zly := range []string{link(3), link(2), "/karta", "/karta?picc_data=" + strings.Repeat("0", 32) + "&cmac=" + strings.Repeat("0", 16),
		"/karta?picc_data=" + strings.Repeat("A", 32) + "&cmac=" + strings.Repeat("A", 16)} {
		if w := k.wyslij("GET", zly, nil); w.Code < 400 || strings.Contains(w.Body.String(), `name="kod"`) {
			t.Errorf("przyjęto %s", zly)
		}
	}
	tresc := k.wyslij("GET", link(4), nil).Body.String()
	m := regexp.MustCompile(`name="kod" value="([^"]+)"`).FindStringSubmatch(tresc)
	if m == nil || !zablokowany("telefon") {
		t.Fatal("strona ma zapytać, co odblokować")
	}
	if w := k.wyslij("POST", "/odblokuj", url.Values{"kod": {"zmyslony"}, "urzadzenie": {"telefon"}}); w.Code != 403 || !zablokowany("telefon") {
		t.Error("odblokowano bez karty")
	}
	if w := k.wyslij("POST", "/odblokuj", url.Values{"kod": {m[1]}, "urzadzenie": {"telefon"}}, "Sec-Fetch-Site", "cross-site"); w.Code != 403 {
		t.Error("przyjęto formularz z obcej strony")
	}
	if w := k.wyslij("POST", "/odblokuj", url.Values{"kod": {m[1]}, "urzadzenie": {"telefon"}}); w.Code != 200 || zablokowany("telefon") || !zablokowany("mac") {
		t.Errorf("odblokowanie wybranego urządzenia: %d", w.Code)
	}
	if w := k.wyslij("POST", "/odblokuj", url.Values{"kod": {m[1]}, "urzadzenie": {"mac"}}); w.Code != 403 || !zablokowany("mac") {
		t.Error("kod zadziałał drugi raz")
	}
}

func TestOdblokowanieProstaKarta(t *testing.T) {
	k := nowy(t, false)
	skrot, _ := bcrypt.GenerateFromPassword([]byte("dobre-haslo"), bcrypt.MinCost)
	h, err := (&Panel{Magazyn: k.m, Uslugi: k.u, Skrot: skrot, Adres: "https://z.example.app"}).Handler()
	if err != nil {
		t.Fatal(err)
	}
	k.h = h
	k.zaloguj()
	k.wyslij("POST", "/karty/dodaj", url.Values{"rodzaj": {"prosta"}})
	s := k.m.SekretNowejProstej()
	if s == "" || !strings.Contains(k.wyslij("GET", "/karty", nil).Body.String(), "/karta?k="+s) {
		t.Fatal("panel nie pokazuje linku")
	}
	k.ciasteczko = nil
	przyloz := func() string {
		w := k.wyslij("GET", "/karta?k="+s, nil)
		cel := w.Header().Get("Location")
		if w.Code != 303 || strings.Contains(cel, s) {
			t.Fatalf("%d %s", w.Code, cel)
		}
		return cel
	}
	if !strings.Contains(k.wyslij("GET", przyloz(), nil).Body.String(), "Karta dodana") {
		t.Error("brak potwierdzenia")
	}
	k.m.Wlacz(blokada.Wybor{Urzadzenie: "telefon", Profil: "nauka"})
	cel := przyloz()
	u, _ := url.Parse(cel)
	kod := u.Query().Get("kod")
	if !strings.Contains(k.wyslij("GET", cel, nil).Body.String(), kod) {
		t.Fatal("brak wyboru urządzeń")
	}
	k.wyslij("POST", "/odblokuj", url.Values{"kod": {kod}, "urzadzenie": {"telefon"}})
	if st, _ := k.m.Urzadzenie("telefon"); st.Blokada != nil {
		t.Error("nie odblokowano")
	}
	if w := k.wyslij("GET", cel, nil); w.Code != 403 {
		t.Error("adres z kodem zadziałał drugi raz")
	}
	if w := k.wyslij("GET", "/karta?k=zmyslony", nil); w.Code != 403 {
		t.Error("przyjęto zmyślony link")
	}
}
