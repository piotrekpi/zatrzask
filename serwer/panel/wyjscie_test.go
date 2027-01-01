package panel

import (
	"net/url"
	"strings"
	"testing"
)

func TestWyjscieWPanelu(t *testing.T) {
	k := nowy(t)
	for _, s := range []string{"start", "uzyj", "anuluj"} {
		if w := k.wyslij("POST", "/wyjscie/"+s, nil); w.Header().Get("Location") != "/logowanie" {
			t.Errorf("%s bez logowania: %d", s, w.Code)
		}
	}
	k.zaloguj()
	if w := k.wyslij("POST", "/wyjscie/start", nil); w.Code != 400 {
		t.Errorf("start bez blokady: %d", w.Code)
	}
	k.wyslij("POST", "/blokada", wlacz)
	if w := k.wyslij("POST", "/wyjscie/start", url.Values{}, "Sec-Fetch-Site", "cross-site"); w.Code != 403 {
		t.Errorf("formularz z obcej strony: %d", w.Code)
	}
	if w := k.wyslij("POST", "/wyjscie/start", nil); w.Code != 303 {
		t.Fatalf("start: %d", w.Code)
	}
	if tresc := k.wyslij("GET", "/wyjscie", nil).Body.String(); !strings.Contains(tresc, `data-odlicz="600"`) || strings.Contains(tresc, "/wyjscie/uzyj") {
		t.Error("strona powinna odliczać i nie pokazywać jeszcze przycisku")
	}
	if w := k.wyslij("POST", "/wyjscie/uzyj", nil); w.Code != 400 || k.zablokowane() != 2 {
		t.Errorf("odblokowanie bez czekania: %d", w.Code)
	}
	if !strings.Contains(k.wyslij("GET", "/", nil).Body.String(), "Wyjście awaryjne trwa") {
		t.Error("strona główna nie pokazuje trwającego wyjścia")
	}
	if w := k.wyslij("POST", "/wyjscie/anuluj", nil); w.Code != 303 || k.m.Wyjscie().Trwa {
		t.Errorf("anulowanie: %d", w.Code)
	}
}
