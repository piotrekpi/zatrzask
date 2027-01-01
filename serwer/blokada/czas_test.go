package blokada

import (
	"errors"
	"testing"
	"time"
)

type proba struct {
	*Magazyn
	t    *testing.T
	czas time.Time
	kat  string
}

func zZegarem(t *testing.T, czas string) *proba {
	p := &proba{t: t, kat: t.TempDir()}
	p.ustaw(czas)
	p.restart()
	return p
}
func (p *proba) restart() {
	p.Magazyn = otworz(p.t, p.kat)
	p.teraz = func() time.Time { return p.czas }
}
func (p *proba) ustaw(czas string) {
	c, err := time.ParseInLocation("2006-01-02 15:04", czas, Strefa)
	if err != nil {
		p.t.Fatal(err)
	}
	p.czas = c
}
func (p *proba) trwa(id string) bool {
	p.t.Helper()
	if err := p.Tyknij(); err != nil {
		p.t.Fatal(err)
	}
	s, _ := p.Urzadzenie(id)
	return s.Blokada != nil
}
func (p *proba) dobrze(err error) {
	p.t.Helper()
	if err != nil {
		p.t.Fatal(err)
	}
}

func TestBlokadaNaCzas(t *testing.T) {
	p := zZegarem(t, "2027-01-04 10:00")
	for _, za := range []time.Duration{-time.Hour, time.Minute, 30 * time.Hour} {
		if p.WlaczNa(p.czas.Add(za), false, Wybor{Telefon, "nauka"}) == nil {
			t.Errorf("przyjęto czas %v", za)
		}
	}
	if p.WlaczNa(time.Time{}, true, Wybor{Telefon, "nauka"}) == nil {
		t.Error("tryb bez odwrotu bez końca")
	}
	p.dobrze(p.WlaczNa(p.czas.Add(time.Hour), false, Wybor{Telefon, "nauka"}))
	p.ustaw("2027-01-04 10:59")
	if !p.trwa(Telefon) {
		t.Error("skończyła się za wcześnie")
	}
	p.dobrze(p.Przedluz(Telefon))
	p.restart()
	p.ustaw("2027-01-04 11:29")
	if !p.trwa(Telefon) {
		t.Error("nie została przedłużona")
	}
	p.ustaw("2027-01-04 15:00") // serwer był wyłączony dłużej, niż trwała blokada
	p.restart()
	if p.trwa(Telefon) {
		t.Error("nie skończyła się")
	}
	if s := p.Statystyki(); s.Dzis != 90*time.Minute || s.Ostatnie[0].Koniec != KoniecCzas {
		t.Errorf("statystyki: %v %+v", s.Dzis, s.Ostatnie)
	}
	if p.Przedluz(Telefon) == nil {
		t.Error("przedłużono zakończoną")
	}
}

func TestBezOdwrotu(t *testing.T) {
	p := zZegarem(t, "2027-01-04 10:00")
	p.dobrze(p.WlaczNa(p.czas.Add(2*time.Hour), true, Wybor{Telefon, "nauka"}))
	if err := p.Wylacz(Telefon); !errors.Is(err, ErrBezOdwrotu) {
		t.Errorf("karta: %v", err)
	}
	if p.ZacznijWyjscie() == nil {
		t.Error("zaczęto wyjście awaryjne")
	}
	p.dobrze(p.Wlacz(Wybor{Mac, "nauka"}))
	if err := p.Wylacz(Mac, Telefon); err == nil || !p.trwa(Mac) {
		t.Error("odblokowano część urządzeń mimo błędu")
	}
	p.dobrze(p.ZacznijWyjscie())
	p.czas = p.czas.Add(CzasCzekania)
	p.dobrze(p.UzyjWyjscia())
	if p.trwa(Mac) || !p.trwa(Telefon) {
		t.Error("wyjście awaryjne miało odblokować tylko Maca")
	}
	if p.UsunUrzadzenie(Telefon) == nil || p.WlaczNa(p.czas.Add(5*time.Minute), false, Wybor{Telefon, "nauka"}) == nil {
		t.Error("obejście przez usunięcie lub krótszą blokadę")
	}
	p.ustaw("2027-01-04 12:00")
	if p.trwa(Telefon) {
		t.Error("nie skończyła się o czasie")
	}
}

func TestHarmonogram(t *testing.T) {
	p := zZegarem(t, "2027-01-04 10:00") // poniedziałek
	plan := Plan{Nazwa: "Szkoła", Dni: []int{1, 2, 3, 4, 5}, Od: "08:00", Do: "14:00", Urzadzenia: []string{Telefon}, Profil: "nauka", Wlaczony: true}
	for _, zmien := range []func(*Plan){
		func(x *Plan) { x.Dni = nil }, func(x *Plan) { x.Do = "08:00" }, func(x *Plan) { x.Od = "25:00" },
		func(x *Plan) { x.Urzadzenia = []string{"inne"} }, func(x *Plan) { x.Profil = "inny" }, func(x *Plan) { x.Nazwa = " " },
	} {
		zly := plan
		if zmien(&zly); p.ZapiszPlan(zly) == nil {
			t.Errorf("przyjęto %+v", zly)
		}
	}
	p.dobrze(p.ZapiszPlan(plan))
	if p.trwa(Telefon) {
		t.Error("zapisanie planu od razu zablokowało")
	}
	p.ustaw("2027-01-05 07:59")
	if p.trwa(Telefon) {
		t.Error("za wcześnie")
	}
	p.ustaw("2027-01-05 08:00")
	if !p.trwa(Telefon) || p.trwa(Mac) {
		t.Fatal("plan nie zadziałał")
	}
	id := p.Plany()[0].ID
	if p.UsunPlan(id) == nil || p.ZapiszPlan(func() Plan { x := plan; x.ID = id; return x }()) == nil || p.UsunProfil("nauka") == nil {
		t.Error("zmieniono plan w trakcie blokady")
	}
	p.dobrze(p.Wylacz(Telefon)) // karta
	p.restart()
	p.ustaw("2027-01-05 09:00")
	if p.trwa(Telefon) {
		t.Error("plan zablokował z powrotem po karcie")
	}
	p.ustaw("2027-01-06 13:00") // serwer wstał w trakcie okna
	if !p.trwa(Telefon) {
		t.Error("plan nie zadziałał następnego dnia")
	}
	p.ustaw("2027-01-06 14:00")
	if p.trwa(Telefon) {
		t.Error("plan się nie skończył")
	}
	p.ustaw("2027-01-09 10:00") // sobota
	if p.trwa(Telefon) {
		t.Error("plan zadziałał w sobotę")
	}

	// Przez północ, z niedzieli na poniedziałek.
	p.dobrze(p.ZapiszPlan(Plan{Nazwa: "Sen", Dni: []int{7}, Od: "22:00", Do: "06:00", Urzadzenia: []string{Mac}, Profil: "noc", Wlaczony: true}))
	p.ustaw("2027-01-10 23:00")
	if !p.trwa(Mac) {
		t.Error("plan nocny nie zadziałał")
	}
	p.ustaw("2027-01-11 05:59")
	if !p.trwa(Mac) {
		t.Error("plan nocny skończył się za wcześnie")
	}
	p.ustaw("2027-01-11 06:00")
	if p.trwa(Mac) {
		t.Error("plan nocny trwa za długo")
	}
}

func TestStatystyki(t *testing.T) {
	p := zZegarem(t, "2027-01-04 22:00")
	if s := p.Statystyki(); s.Lacznie != 0 || len(s.Dni) != 7 || len(s.Mapa) != 12 || s.Cel != 10 {
		t.Errorf("puste: %+v", s)
	}
	// Dwa urządzenia naraz liczą się raz, a noc dzieli się na dwa dni.
	p.dobrze(p.Wlacz(Wybor{Telefon, "nauka"}))
	p.ustaw("2027-01-04 23:00")
	p.dobrze(p.Wlacz(Wybor{Mac, "noc"}))
	p.ustaw("2027-01-05 01:00")
	p.dobrze(p.Wylacz(Telefon, Mac))
	s := p.Statystyki()
	if s.Dzis != time.Hour || s.Tydzien != 3*time.Hour || s.Najdluzsza != 3*time.Hour || s.Sesji != 1 || s.Seria != 2 {
		t.Errorf("noc: %+v", s)
	}
	if s.Urzadzenia[0] != (Suma{"iPhone", 3 * time.Hour}) || s.Profile[1] != (Suma{"Noc", 2 * time.Hour}) || s.Rekord.Czas != 2*time.Hour {
		t.Errorf("sumy: %+v %+v %+v", s.Urzadzenia, s.Profile, s.Rekord)
	}
	// Trwająca liczy się od razu, a wczorajsza seria czeka do końca dnia.
	p.ustaw("2027-01-06 12:00")
	if s := p.Statystyki(); s.Seria != 2 {
		t.Errorf("seria przerwana przed końcem dnia: %d", s.Seria)
	}
	p.dobrze(p.Wlacz(Wybor{Telefon, "nauka"}))
	p.ustaw("2027-01-06 12:30")
	if s := p.Statystyki(); s.Dzis != 30*time.Minute || s.Seria != 3 {
		t.Errorf("trwająca: %v %d", s.Dzis, s.Seria)
	}
	p.dobrze(p.Wylacz(Telefon))
	p.ustaw("2027-01-11 12:00")
	if s := p.Statystyki(); s.Seria != 0 || s.NajdluzszaSeria != 3 || s.Tydzien != 0 || s.Poprzedni != 3*time.Hour+30*time.Minute {
		t.Errorf("następny tydzień: %+v", s)
	}
	// Zmiana czasu: 28 marca 2027 ma 23 godziny.
	p.ustaw("2027-03-28 00:00")
	p.dobrze(p.Wlacz(Wybor{Telefon, "nauka"}))
	p.ustaw("2027-03-29 00:00")
	if s := p.Statystyki(); s.Rekord.Czas != 23*time.Hour {
		t.Errorf("zmiana czasu: %v", s.Rekord)
	}
	if p.UstawCel(7) == nil || p.UstawCel(20) != nil || p.Statystyki().Cel != 20 {
		t.Error("cel")
	}
}
