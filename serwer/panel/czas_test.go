package panel

import (
	"encoding/hex"
	"maps"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/piotrekpi/zatrzask/serwer/blokada"
	"github.com/piotrekpi/zatrzask/serwer/karta"
)

func TestCzasZFormularza(t *testing.T) {
	teraz := time.Date(2027, 1, 4, 20, 0, 0, 0, blokada.Strefa)
	for _, x := range []struct{ czas, godzina, chce string }{
		{"", "", ""}, {"30", "", "04 20:30"}, {"do", "22:15", "04 22:15"}, {"do", "06:00", "05 06:00"}, {"do", "20:00", "05 20:00"},
		{"do", "", "blad"}, {"do", "99:00", "blad"}, {"abc", "", "blad"}, {"1", "", "blad"}, {"99999", "", "blad"},
	} {
		do, err := czasZFormularza(x.czas, x.godzina, teraz)
		jest := ""
		if err != nil {
			jest = "blad"
		} else if !do.IsZero() {
			jest = do.In(blokada.Strefa).Format("02 15:04")
		}
		if jest != x.chce {
			t.Errorf("%+v: %q", x, jest)
		}
	}
}

func TestBezOdwrotuWPanelu(t *testing.T) {
	k := nowy(t)
	k.zaloguj()
	k.m.ZacznijDodawanieKarty(false)
	klucz, _ := hex.DecodeString(k.m.KluczNowejKarty())
	link := func(n uint32) string {
		p, c := karta.Przyloz(klucz, "04AABBCCDDEEFF", n)
		return "/karta?picc_data=" + p + "&cmac=" + c
	}
	k.wyslij("GET", link(1), nil)

	f := maps.Clone(wlacz)
	f.Set("bez_odwrotu", "1")
	if w := k.wyslij("POST", "/blokada", f); w.Code != 400 || k.zablokowane() != 0 {
		t.Errorf("bez odwrotu bez czasu: %d", w.Code)
	}
	f.Set("czas", "60")
	if w := k.wyslij("POST", "/blokada", f); w.Code != 303 || k.zablokowane() != 2 {
		t.Fatalf("włączenie: %d", w.Code)
	}
	tresc := k.wyslij("GET", "/", nil).Body.String()
	for _, x := range []string{"data-od=", "data-odlicz=", "Bez odwrotu", "Trwa tryb bez odwrotu"} {
		if !strings.Contains(tresc, x) {
			t.Errorf("strona główna: brak %q", x)
		}
	}
	if strings.Contains(tresc, "Nie mam karty") {
		t.Error("strona proponuje wyjście awaryjne")
	}
	if tresc := k.wyslij("GET", link(2), nil).Body.String(); strings.Contains(tresc, `name="kod"`) || !strings.Contains(tresc, "Karta go nie skróci") {
		t.Error("karta proponuje odblokowanie")
	}
	if w := k.wyslij("POST", "/wyjscie/start", nil); w.Code != 400 {
		t.Errorf("wyjście awaryjne: %d", w.Code)
	}
	if w := k.wyslij("POST", "/przedluz/mac", nil); w.Code != 303 {
		t.Errorf("przedłużenie: %d", w.Code)
	}
	if k.zablokowane() != 2 {
		t.Error("coś odblokowało")
	}
}

func TestHarmonogramIStatystyki(t *testing.T) {
	k := nowy(t)
	for _, s := range []string{"/statystyki", "/harmonogram", "/harmonogram/nowy"} {
		if w := k.wyslij("GET", s, nil); w.Code != 303 {
			t.Errorf("%s bez logowania: %d", s, w.Code)
		}
	}
	k.zaloguj()
	f := url.Values{"nazwa": {"<i>Szkoła"}, "dzien": {"1", "3"}, "od": {"08:00"}, "do": {"14:00"}, "urzadzenie": {"mac"}, "profil": {"nauka"}, "wlaczony": {"1"}}
	if w := k.wyslij("POST", "/harmonogram/zapisz", f); w.Code != 303 {
		t.Fatalf("zapis: %d %s", w.Code, w.Body)
	}
	if tresc := k.wyslij("GET", "/harmonogram", nil).Body.String(); !strings.Contains(tresc, "Pn, Śr, 08:00–14:00") || strings.Contains(tresc, "<i>") {
		t.Error("lista planów")
	}
	id := k.m.Plany()[0].ID
	if w := k.wyslij("GET", "/harmonogram/"+id, nil); w.Code != 200 || strings.Count(w.Body.String(), " checked") != 4 {
		t.Errorf("edycja: %d", w.Code)
	}
	f.Del("dzien")
	if w := k.wyslij("POST", "/harmonogram/zapisz", f); w.Code != 400 {
		t.Errorf("bez dni: %d", w.Code)
	}
	k.wyslij("POST", "/harmonogram/"+id+"/usun", nil)
	if len(k.m.Plany()) != 0 {
		t.Error("plan nie został usunięty")
	}
	if w := k.wyslij("GET", "/statystyki", nil); w.Code != 200 || strings.Count(w.Body.String(), `class="slupek"`) != 7 {
		t.Errorf("statystyki: %d", w.Code)
	}
	if w := k.wyslij("POST", "/statystyki/cel", url.Values{"cel": {"20"}}); w.Code != 303 || k.m.Statystyki().Cel != 20 {
		t.Errorf("cel: %d", w.Code)
	}
}
