package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/miekg/dns"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/piotrekpi/zatrzask/serwer/instalator"
)

const (
	nazwaUslugi  = "Zatrzask"
	kluczProgram = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\Zatrzask`
	kluczWlasny  = `SOFTWARE\Zatrzask`
)

var katalog = filepath.Join(os.Getenv("ProgramFiles"), "Zatrzask")

func main() {
	polecenie := ""
	if len(os.Args) > 1 {
		polecenie = os.Args[1]
	}
	if polecenie == "usluga" { // tak uruchamia nas Windows
		if err := svc.Run(nazwaUslugi, program{}); err != nil {
			zapiszBlad("usługa: %v", err)
		}
		return
	}
	if !windows.GetCurrentProcessToken().IsElevated() {
		if err := jakoAdministrator(polecenie); err != nil {
			zakoncz(errors.New("instalacja wymaga zgody administratora"))
		}
		return
	}
	switch polecenie {
	case "instaluj":
		zakoncz(instaluj())
	case "odinstaluj":
		zakoncz(odinstaluj())
	default:
		fmt.Print("Zatrzask DNS\n\n  1) Zainstaluj lub zaktualizuj\n  2) Odinstaluj\n\nWybierz 1 lub 2 i naciśnij Enter: ")
		switch czytaj() {
		case "1":
			zakoncz(instaluj())
		case "2":
			zakoncz(odinstaluj())
		}
	}
}

func jakoAdministrator(polecenie string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	runas, _ := windows.UTF16PtrFromString("runas")
	plik, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	arg, _ := windows.UTF16PtrFromString(polecenie)
	return windows.ShellExecute(0, runas, plik, arg, nil, windows.SW_SHOWNORMAL)
}

var wejscie = bufio.NewReader(os.Stdin)

func czytaj() string {
	linia, _ := wejscie.ReadString('\n')
	return strings.TrimSpace(linia)
}

func zakoncz(err error) {
	if err != nil {
		fmt.Println("\nBŁĄD:", err)
	}
	fmt.Print("\nNaciśnij Enter, aby zamknąć okno.")
	czytaj()
	if err != nil {
		os.Exit(1)
	}
}

func otworzPolaczenie() (*polaczenie, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	f, err := os.Open(exe)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	adres, err := instalator.Odczytaj(f, info.Size())
	if err != nil {
		return nil, err
	}
	return nowePolaczenie(adres, filepath.Join(katalog, "adres-ip"))
}

// --- instalacja ---

func instaluj() error {
	fmt.Println("\nSprawdzam połączenie z serwerem...")
	p, err := otworzPolaczenie()
	if err != nil {
		return err
	}
	ctx, anuluj := context.WithTimeout(context.Background(), 15*time.Second)
	p.lacznik.zapytajSystem(ctx)
	anuluj()
	if err := sprobuj(5, func() error {
		ctx, anuluj := context.WithTimeout(context.Background(), 5*time.Second)
		defer anuluj()
		_, err := p.przekaznik.serwer.Zapytaj(ctx, new(dns.Msg).SetQuestion("example.com.", dns.TypeA))
		return err
	}); err != nil {
		return fmt.Errorf("serwer Zatrzask nie odpowiada, więc nic nie zmieniam (%w)", err)
	}

	fmt.Println("Instaluję...")
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	if err := zatrzymajUsluge(m); err != nil {
		return err
	}
	exe, err := skopiujProgram()
	if err != nil {
		return err
	}
	os.WriteFile(filepath.Join(katalog, "adres-ip"), []byte(p.lacznik.ip), 0o644)
	s, err := m.OpenService(nazwaUslugi)
	if err != nil {
		s, err = m.CreateService(nazwaUslugi, exe, mgr.Config{
			StartType: mgr.StartAutomatic, DisplayName: "Zatrzask DNS",
			Description: "Kieruje zapytania DNS tego komputera na Twój serwer Zatrzask.",
		}, "usluga")
		if err != nil {
			return fmt.Errorf("nie można utworzyć usługi: %w", err)
		}
	}
	defer s.Close()
	ponow := mgr.RecoveryAction{Type: mgr.ServiceRestart, Delay: 5 * time.Second}
	s.SetRecoveryActions([]mgr.RecoveryAction{ponow, ponow, ponow}, 3600)
	s.SetRecoveryActionsOnNonCrashFailures(true)
	wpiszDoListyProgramow(exe)

	err = s.Start()
	if err == nil {
		err = sprobuj(20, func() error {
			odp, _, err := (&dns.Client{Timeout: 5 * time.Second}).Exchange(new(dns.Msg).SetQuestion("example.com.", dns.TypeA), "127.0.0.1:53")
			if err == nil && odp.Rcode != dns.RcodeSuccess {
				err = errors.New(dns.RcodeToString[odp.Rcode])
			}
			return err
		})
	}
	if err != nil {
		usun(m)
		return fmt.Errorf("usługa nie zadziałała, więc cofam zmiany (%w). Port 53 może zajmować inny program", err)
	}
	fmt.Println("\nGotowe. Ten komputer używa teraz Zatrzasku.")
	fmt.Println("Odinstalujesz go w Ustawieniach, w zakładce Aplikacje.")
	return nil
}

func sprobuj(ile int, f func() error) (err error) {
	for i := range ile {
		if i > 0 {
			time.Sleep(500 * time.Millisecond)
		}
		if err = f(); err == nil {
			return nil
		}
	}
	return err
}

func skopiujProgram() (string, error) {
	if err := os.MkdirAll(katalog, 0o755); err != nil {
		return "", err
	}
	zrodlo, err := os.Executable()
	if err != nil {
		return "", err
	}
	cel := filepath.Join(katalog, "zatrzask.exe")
	if strings.EqualFold(zrodlo, cel) {
		return cel, nil
	}
	f, err := os.Open(zrodlo)
	if err != nil {
		return "", err
	}
	defer f.Close()
	odlozProgram(cel)
	os.Remove(filepath.Join(katalog, "adres-ip"))
	nowy, err := os.OpenFile(cel, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return "", err
	}
	_, err = io.Copy(nowy, f)
	return cel, errors.Join(err, nowy.Close())
}

// odlozProgram usuwa plik, a jeśli jest uruchomiony, zmienia mu nazwę i zleca usunięcie przy
// restarcie. Zmiana nazwy chroni przed skasowaniem programu zainstalowanego ponownie przed restartem.
func odlozProgram(cel string) {
	if err := os.Remove(cel); err == nil || errors.Is(err, os.ErrNotExist) {
		return
	}
	stary := fmt.Sprintf("%s.%d.usuniety", cel, time.Now().UnixNano())
	if os.Rename(cel, stary) == nil {
		if sciezka, err := windows.UTF16PtrFromString(stary); err == nil {
			windows.MoveFileEx(sciezka, nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT)
		}
	}
}

func wpiszDoListyProgramow(exe string) {
	k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, kluczProgram, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	k.SetStringValue("DisplayName", "Zatrzask DNS")
	k.SetStringValue("Publisher", "Zatrzask")
	k.SetStringValue("InstallLocation", katalog)
	k.SetStringValue("UninstallString", `"`+exe+`" odinstaluj`)
	k.SetDWordValue("NoModify", 1)
	k.SetDWordValue("NoRepair", 1)
}

// --- odinstalowanie ---

func odinstaluj() error {
	if p, err := otworzPolaczenie(); err == nil && p.blokadaTrwa() {
		return errors.New("trwa blokada tego komputera. Najpierw ją zakończ")
	}
	fmt.Println("\nUsuwam...")
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	if err := usun(m); err != nil {
		return err
	}
	fmt.Println("\nGotowe. Komputer używa znowu zwykłego DNS.")
	return nil
}

func usun(m *mgr.Mgr) error {
	if err := zatrzymajUsluge(m); err != nil {
		return err
	}
	if err := przywrocDNS(); err != nil {
		return fmt.Errorf("nie udało się przywrócić DNS: %w", err)
	}
	systemowy("ipconfig.exe", "/flushdns")
	if s, err := m.OpenService(nazwaUslugi); err == nil {
		err = s.Delete()
		s.Close()
		if err != nil {
			return fmt.Errorf("nie można usunąć usługi: %w", err)
		}
	}
	registry.DeleteKey(registry.LOCAL_MACHINE, kluczProgram)
	registry.DeleteKey(registry.LOCAL_MACHINE, kluczKopii)
	registry.DeleteKey(registry.LOCAL_MACHINE, kluczWlasny)
	odlozProgram(filepath.Join(katalog, "zatrzask.exe"))
	os.Remove(filepath.Join(katalog, "adres-ip"))
	os.Remove(plikBledow())
	os.Remove(katalog) // zostanie do restartu, jeśli program właśnie z niego działa
	return nil
}

func zatrzymajUsluge(m *mgr.Mgr) error {
	s, err := m.OpenService(nazwaUslugi)
	if err != nil {
		return nil // nie ma czego zatrzymywać
	}
	defer s.Close()
	s.Control(svc.Stop) // błąd oznacza, że już nie działa; stan sprawdzamy niżej
	for range 60 {
		stan, err := s.Query()
		if err != nil {
			return err
		}
		if stan.State == svc.Stopped {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return errors.New("usługa Zatrzask nie chce się zatrzymać. Uruchom komputer ponownie i spróbuj jeszcze raz")
}

// --- usługa ---

type program struct{}

func (program) Execute(_ []string, zadania <-chan svc.ChangeRequest, stan chan<- svc.Status) (bool, uint32) {
	stan <- svc.Status{State: svc.StartPending}
	p, err := otworzPolaczenie()
	if err != nil {
		zapiszBlad("%v", err)
		przywrocDNS()
		return true, 1
	}
	zamknij, err := p.przekaznik.uruchom("127.0.0.1:53")
	if err != nil {
		zapiszBlad("port 53: %v", err)
		przywrocDNS() // bez działającego programu komputer nie może wskazywać na 127.0.0.1
		return true, 2
	}
	defer zamknij()
	pilnowanie := &pilnowanie{rodziny: []rodzina{ipv4}, proby: map[string]time.Time{}}
	if zamknij6, err := p.przekaznik.uruchom("[::1]:53"); err == nil {
		defer zamknij6()
		pilnowanie.rodziny = append(pilnowanie.rodziny, ipv6)
	}
	stan <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	pilnowanie.sprawdz()
	systemowy("ipconfig.exe", "/flushdns")
	co := time.NewTicker(3 * time.Second)
	defer co.Stop()
	for {
		select {
		case <-co.C:
			pilnowanie.sprawdz()
		case z := <-zadania:
			switch z.Cmd {
			case svc.Interrogate:
				stan <- z.CurrentStatus
			case svc.Stop, svc.Shutdown:
				stan <- svc.Status{State: svc.StopPending, WaitHint: 15000}
				if err := przywrocDNS(); err != nil {
					zapiszBlad("przywracanie DNS: %v", err)
				}
				return false, 0
			}
		}
	}
}

func plikBledow() string { return filepath.Join(katalog, "bledy.txt") }

// zapiszBlad zapisuje ostatnie błędy programu. Nigdy nie trafiają tam pytane domeny.
func zapiszBlad(format string, a ...any) {
	flagi := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if i, err := os.Stat(plikBledow()); err == nil && i.Size() > 100<<10 {
		flagi |= os.O_TRUNC
	}
	if f, err := os.OpenFile(plikBledow(), flagi, 0o644); err == nil {
		fmt.Fprintf(f, time.Now().Format(time.DateTime)+" "+format+"\r\n", a...)
		f.Close()
	}
}
