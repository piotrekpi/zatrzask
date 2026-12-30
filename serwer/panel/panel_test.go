package panel

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/piotrekpi/zatrzask/serwer/blokada"
)

type klient struct {
	t          *testing.T
	h          http.Handler
	m          *blokada.Magazyn
	u          *blokada.Uslugi
	ciasteczko *http.Cookie
}

func nowy(t *testing.T, testowy bool) *klient {
	t.Helper()
	dane, err := os.ReadFile("../uslugi.json")
	if err != nil {
		t.Fatal(err)
	}
	u, err := blokada.WczytajUslugi(dane)
	if err != nil {
		t.Fatal(err)
	}
	m, err := blokada.Otworz(t.TempDir(), u, "")
	if err != nil {
		t.Fatal(err)
	}
	skrot, _ := bcrypt.GenerateFromPassword([]byte("dobre-haslo"), bcrypt.MinCost)
	h, err := (&Panel{Magazyn: m, Uslugi: u, Skrot: skrot, Testowy: testowy}).Handler()
	if err != nil {
		t.Fatal(err)
	}
	return &klient{t: t, h: h, m: m, u: u}
}

func (k *klient) wyslij(metoda, sciezka string, f url.Values, naglowki ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(metoda, sciezka, strings.NewReader(f.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for i := 0; i+1 < len(naglowki); i += 2 {
		r.Header.Set(naglowki[i], naglowki[i+1])
	}
	if k.ciasteczko != nil {
		r.AddCookie(k.ciasteczko)
	}
	w := httptest.NewRecorder()
	k.h.ServeHTTP(w, r)
	return w
}

func (k *klient) zaloguj() {
	w := k.wyslij("POST", "/logowanie", url.Values{"haslo": {"dobre-haslo"}})
	if w.Code != 303 || len(w.Result().Cookies()) != 1 {
		k.t.Fatalf("logowanie: %d", w.Code)
	}
	k.ciasteczko = w.Result().Cookies()[0]
	if !k.ciasteczko.HttpOnly || k.ciasteczko.SameSite != http.SameSiteStrictMode {
		k.t.Error("ciasteczko bez zabezpieczeń")
	}
}

func (k *klient) zablokowane() (n int) {
	for _, s := range k.m.Statusy() {
		if s.Blokada != nil {
			n++
		}
	}
	return n
}

var wlacz = url.Values{"urzadzenie": {"telefon", "mac"}, "profil-telefon": {"nauka"}, "profil-mac": {"noc"}}

func TestBezLogowaniaNicNieDziala(t *testing.T) {
	k := nowy(t, true)
	for _, p := range [][2]string{{"GET", "/"}, {"GET", "/profile"}, {"GET", "/profile/nauka"}, {"POST", "/blokada"}, {"POST", "/profile/zapisz"}, {"POST", "/profile/nauka/usun"}, {"POST", "/testowe-wylaczenie"}, {"GET", "/urzadzenia"}, {"GET", "/urzadzenia/mac"}, {"POST", "/urzadzenia/nowe"}, {"POST", "/urzadzenia/mac"}, {"POST", "/urzadzenia/mac/usun"}} {
		if w := k.wyslij(p[0], p[1], wlacz); w.Code != 303 || w.Header().Get("Location") != "/logowanie" {
			t.Errorf("%v: %d", p, w.Code)
		}
	}
	if k.zablokowane() != 0 || len(k.m.Profile()) != 2 || len(k.m.Statusy()) != 2 {
		t.Error("zmiana bez logowania")
	}
}

func TestLogowanie(t *testing.T) {
	k := nowy(t, false)
	for i := range 6 {
		w, chce := k.wyslij("POST", "/logowanie", url.Values{"haslo": {"zle"}}), 401
		if i == 5 {
			chce = 429
		}
		if w.Code != chce {
			t.Errorf("próba %d: %d", i, w.Code)
		}
	}
	k = nowy(t, false)
	k.zaloguj()
	stare := k.ciasteczko
	if w := k.wyslij("GET", "/", nil); w.Code != 200 {
		t.Errorf("główna: %d", w.Code)
	}
	k.wyslij("POST", "/wyloguj", nil)
	k.ciasteczko = stare
	if w := k.wyslij("GET", "/", nil); w.Code != 303 {
		t.Error("sesja działa po wylogowaniu")
	}
}

func TestWlaczanieBezWylacznika(t *testing.T) {
	k := nowy(t, false)
	k.zaloguj()
	if w := k.wyslij("POST", "/blokada", wlacz, "Sec-Fetch-Site", "cross-site"); w.Code != 403 || k.zablokowane() != 0 {
		t.Errorf("formularz z obcej strony: %d", w.Code)
	}
	if w := k.wyslij("POST", "/blokada", url.Values{"profil-mac": {"nauka"}}); w.Code != 400 {
		t.Errorf("bez urządzenia: %d", w.Code)
	}
	if w := k.wyslij("POST", "/blokada", wlacz); w.Code != 303 || k.zablokowane() != 2 {
		t.Fatalf("włączenie: %d", w.Code)
	}
	if w := k.wyslij("POST", "/blokada", wlacz); w.Code != 400 {
		t.Errorf("drugie włączenie: %d", w.Code)
	}
	if w := k.wyslij("POST", "/testowe-wylaczenie", nil); w.Code < 400 || k.zablokowane() != 2 {
		t.Errorf("wyłącznik testowy działa bez trybu testowego: %d", w.Code)
	}
	if tresc := k.wyslij("GET", "/", nil).Body.String(); strings.Contains(tresc, "testowe-wylaczenie") || !strings.Contains(tresc, "Zablokowany") {
		t.Error("zła strona główna podczas blokady")
	}
}

func TestProfilWPanelu(t *testing.T) {
	k := nowy(t, true)
	k.zaloguj()
	f := url.Values{"nazwa": {"<b>Sesja</b>"}, "usluga": {"x"}, "domeny": {"reddit.com, wykop.pl\nallegro.pl"}}
	if w := k.wyslij("POST", "/profile/zapisz", f); w.Code != 303 {
		t.Fatalf("zapis: %d", w.Code)
	}
	if p := k.m.Profile()[2]; len(p.Domeny) != 3 {
		t.Errorf("%+v", p)
	}
	if tresc := k.wyslij("GET", "/profile", nil).Body.String(); strings.Contains(tresc, "<b>Sesja") {
		t.Error("nazwa profilu nie jest zabezpieczona przed HTML")
	}
	f.Set("domeny", "to nie domena")
	f.Set("nazwa", "Inny")
	if w := k.wyslij("POST", "/profile/zapisz", f); w.Code != 400 || !strings.Contains(w.Body.String(), "to nie domena</textarea>") {
		t.Errorf("zła domena: %d", w.Code)
	}
	k.wyslij("POST", "/blokada", wlacz)
	if tresc := k.wyslij("GET", "/profile/nauka", nil).Body.String(); strings.Count(tresc, " checked disabled>") != 5 {
		t.Error("usługi aktywnego profilu powinny być zamknięte")
	}
	if w := k.wyslij("POST", "/profile/zapisz", url.Values{"id": {"nauka"}, "nazwa": {"Nauka"}}); w.Code != 400 {
		t.Errorf("złagodzenie aktywnego profilu: %d", w.Code)
	}
	if w := k.wyslij("POST", "/testowe-wylaczenie", nil); w.Code != 303 || k.zablokowane() != 0 {
		t.Errorf("wyłącznik testowy: %d", w.Code)
	}
	if w := k.wyslij("GET", "/profile/nie-ma", nil); w.Code != 404 {
		t.Errorf("nieznany profil: %d", w.Code)
	}
}
