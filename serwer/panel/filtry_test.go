package panel

import (
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/piotrekpi/zatrzask/serwer/blokada"
)

func TestStronaFiltrow(t *testing.T) {
	k := nowy(t, false)
	if w := k.wyslij("POST", "/filtry", url.Values{"filtr-reklamy": {"telefon"}}); w.Header().Get("Location") != "/logowanie" {
		t.Fatal("zmiana filtrów bez logowania")
	}
	k.zaloguj()
	if w := k.wyslij("POST", "/filtry", url.Values{"filtr-reklamy": {"telefon", "mac"}, "filtr-dorosli": {"telefon"}, "wyjatki": {"a.pl\nb.pl"}}); w.Code != 303 {
		t.Fatalf("zapis: %d", w.Code)
	}
	tel, _ := k.m.Urzadzenie("telefon")
	mac, _ := k.m.Urzadzenie("mac")
	if strings.Join(tel.Filtry, " ") != "reklamy dorosli" || strings.Join(mac.Filtry, " ") != "reklamy" || len(k.m.WyjatkiFiltrow()) != 2 {
		t.Errorf("%v %v %v", tel.Filtry, mac.Filtry, k.m.WyjatkiFiltrow())
	}
	if b := k.wyslij("GET", "/", nil).Body.String(); !strings.Contains(b, "Filtry: Reklamy i śledzenie, Strony 18&#43;") {
		t.Error("strona główna nie pokazuje filtrów")
	}
	k.m.Wlacz(blokada.Wybor{Urzadzenie: "telefon", Profil: "nauka"})
	w := k.wyslij("POST", "/filtry", url.Values{"filtr-reklamy": {"mac"}})
	if w.Code != 400 || !strings.Contains(w.Body.String(), "Nie można tam wyłączyć filtrów") {
		t.Errorf("łagodzenie w trakcie blokady: %d", w.Code)
	}
}

func TestKazdaUslugaMaIkone(t *testing.T) {
	k := nowy(t, false)
	for _, u := range k.u.Lista() {
		if _, err := os.Stat("statyczne/uslugi/" + u.ID + ".svg"); err != nil {
			t.Error(err)
		}
	}
	if d := k.u.Domyslne(); len(d) != 5 {
		t.Errorf("nowy serwer miałby zablokować na start: %v", d)
	}
}
