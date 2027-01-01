// Zatrzask: resolver DNS-over-HTTPS, który blokuje wybrane domeny.
package main

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/piotrekpi/zatrzask/serwer/blokada"
	"github.com/piotrekpi/zatrzask/serwer/filtry"
	"github.com/piotrekpi/zatrzask/serwer/panel"
	"github.com/piotrekpi/zatrzask/serwer/resolver"
)

//go:embed uslugi.json
var plikUslug []byte

type konfiguracja struct {
	nasluch    string // pusty: wszystkie adresy; lokalnie 127.0.0.1
	port       string
	katalog    string
	host       string // np. zatrzask.up.railway.app; pusty przy pracy lokalnej
	zewnetrzne []string
	kodTestowy string
	skrotHasla string // pusty: skrót jest w pliku w katalogu danych
	railway    bool
	// Tryb lokalny: zwykły DNS dla tego komputera ("mac") albo także dla innych urządzeń w sieci ("mac+siec").
	lokalny string
	portDNS string
	windows string // plik instalatora dla Windows, bez tajnego adresu
}

func wczytajKonfiguracje(env func(string) string) (konfiguracja, error) {
	pierwsza := func(wartosci ...string) string {
		for _, w := range wartosci {
			if w != "" {
				return w
			}
		}
		return ""
	}
	k := konfiguracja{
		nasluch:    env("NASLUCH"),
		port:       pierwsza(env("PORT"), "8080"),
		katalog:    pierwsza(env("KATALOG_DANYCH"), env("RAILWAY_VOLUME_MOUNT_PATH"), "dane"),
		host:       strings.ToLower(pierwsza(env("PUBLICZNY_HOST"), env("RAILWAY_PUBLIC_DOMAIN"))),
		zewnetrzne: strings.Fields(pierwsza(env("ZEWNETRZNY_DNS"), "https://cloudflare-dns.com/dns-query https://dns.google/dns-query")),
		kodTestowy: env("TRYB_TESTOWY"),
		skrotHasla: env("HASLO_PANELU_SKROT"),
		railway:    env("RAILWAY_ENVIRONMENT_ID") != "",
		lokalny:    env("TRYB_LOKALNY"),
		portDNS:    pierwsza(env("PORT_DNS"), "53"),
		windows:    pierwsza(env("INSTALATOR_WINDOWS"), obokProgramu("zatrzask-windows.exe")),
	}
	switch k.lokalny {
	case "":
	case "mac", "mac+siec":
		if k.railway || k.host != "" {
			return k, errors.New("TRYB_LOKALNY nie może działać na publicznym serwerze")
		}
		// Adresy IP zamiast nazw: ten komputer pyta o nazwy właśnie nas.
		k.zewnetrzne = strings.Fields(pierwsza(env("ZEWNETRZNY_DNS"), "https://1.1.1.1/dns-query https://8.8.8.8/dns-query"))
	default:
		return k, errors.New(`TRYB_LOKALNY może mieć wartość "mac" albo "mac+siec"`)
	}
	if k.railway && env("RAILWAY_VOLUME_MOUNT_PATH") == "" {
		return k, errors.New("brak dysku (volume): każde wdrożenie kasowałoby stan blokady")
	}
	if k.kodTestowy != "" && len(k.kodTestowy) < 20 {
		return k, errors.New("TRYB_TESTOWY musi mieć co najmniej 20 znaków")
	}
	for _, z := range k.zewnetrzne {
		if !strings.HasPrefix(z, "https://") {
			return k, errors.New("ZEWNETRZNY_DNS: adresy muszą zaczynać się od https://")
		}
	}
	return k, nil
}

func obokProgramu(plik string) string {
	exe, err := os.Executable()
	if err != nil {
		return plik
	}
	return filepath.Join(filepath.Dir(exe), plik)
}

type program struct {
	http    http.Handler
	magazyn *blokada.Magazyn
	doh     *resolver.DoH
	filtry  *filtry.Silnik
}

func zbuduj(k konfiguracja) (*program, error) {
	uslugi, err := blokada.WczytajUslugi(plikUslug)
	if err != nil {
		return nil, err
	}
	skrot := []byte(k.skrotHasla)
	if len(skrot) == 0 {
		if skrot, err = os.ReadFile(filepath.Join(k.katalog, plikHasla)); err != nil {
			return nil, errors.New("brak hasła do panelu: ustaw je poleceniem ustaw-haslo albo zmienną HASLO_PANELU_SKROT")
		}
	}
	m, err := blokada.Otworz(k.katalog, uslugi, k.host)
	if err != nil {
		return nil, err
	}
	silnik, err := filtry.Nowy(filepath.Join(k.katalog, "listy"), filtry.Wszystkie)
	if err != nil {
		return nil, err
	}
	m.Filtr = silnik.Blokuje
	p := &panel.Panel{
		Magazyn: m, Filtry: silnik, Uslugi: uslugi, Skrot: bytes.TrimSpace(skrot),
		Lokalny: k.lokalny, Windows: k.windows, Testowy: k.kodTestowy != "",
	}
	if k.host != "" {
		p.Adres = "https://" + k.host
	}
	strony, err := p.Handler()
	if err != nil {
		return nil, err
	}
	doh := &resolver.DoH{Znajdz: m.Znajdz, Obserwowane: m.Obserwowane, Zewnetrzny: resolver.NowyZewnetrzny(k.zewnetrzne)}
	mux := http.NewServeMux()
	mux.Handle("/dns/{token}", doh)
	mux.HandleFunc("GET /stan/{token}", func(w http.ResponseWriter, r *http.Request) {
		u, jest := m.Znajdz(r.PathValue("token"))
		switch {
		case !jest:
			http.NotFound(w, r)
		case !u.Pozwol():
			http.Error(w, "za dużo zapytań", http.StatusTooManyRequests)
		case u.Blokada != nil:
			io.WriteString(w, "zablokowane\n")
		default:
			io.WriteString(w, "wolne\n")
		}
	})
	mux.HandleFunc("GET /zdrowie", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "OK\n") })
	mux.Handle("/", strony)
	if k.kodTestowy != "" {
		slog.Warn("TRYB_TESTOWY jest włączony: blokadę można wyłączyć bez karty")
		adres := "http://localhost:" + k.port
		if k.host != "" {
			adres = "https://" + k.host
		}
		dodajTestowe(mux, m, k.kodTestowy, adres)
	}
	return &program{http: mux, magazyn: m, doh: doh, filtry: silnik}, nil
}

const plikHasla = "haslo"

// ustawHaslo czyta hasło ze standardowego wejścia. Z opcją "pokaz" tylko wypisuje skrót
// do wklejenia w zmienną HASLO_PANELU_SKROT na hostingu.
func ustawHaslo(k konfiguracja, wejscie io.Reader, pokaz bool) error {
	linia, err := bufio.NewReader(wejscie).ReadString('\n')
	if err != nil && err != io.EOF {
		return err
	}
	skrot, err := panel.SkrotHasla(strings.TrimRight(linia, "\r\n"))
	if err != nil {
		return err
	}
	if pokaz {
		fmt.Println(string(skrot))
		return nil
	}
	if err := os.MkdirAll(k.katalog, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(k.katalog, plikHasla), skrot, 0o600)
}

func uruchom() error {
	k, err := wczytajKonfiguracje(os.Getenv)
	if err != nil {
		return err
	}
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "ustaw-haslo", "skrot-hasla":
			return ustawHaslo(k, os.Stdin, os.Args[1] == "skrot-hasla")
		default:
			return fmt.Errorf("nieznane polecenie %q", os.Args[1])
		}
	}
	p, err := zbuduj(k)
	if err != nil {
		return err
	}
	if k.lokalny != "" {
		k.nasluch = "127.0.0.1" // panel bez HTTPS tylko dla tego komputera
		l := &resolver.Lokalny{DoH: p.doh, ZnajdzID: p.magazyn.ZnajdzID, Ten: blokada.Mac}
		if k.lokalny == "mac+siec" {
			l.Siec = p.magazyn.PoIP
		}
		// 0.0.0.0, bo macOS pozwala wtedy użyć portu 53 bez sudo. Obcych odrzuca Lokalny.
		zamknij, err := l.Uruchom("0.0.0.0:" + k.portDNS)
		if err != nil {
			return fmt.Errorf("nie można uruchomić lokalnego DNS na porcie %s: %w", k.portDNS, err)
		}
		defer zamknij()
	}
	serwer := &http.Server{
		Addr: net.JoinHostPort(k.nasluch, k.port), Handler: p.http,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 15 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 16 << 10,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go p.filtry.Pracuj(ctx)
	blad := make(chan error, 1)
	go func() { blad <- serwer.ListenAndServe() }()
	slog.Info("serwer działa", "port", k.port)
	select {
	case err := <-blad:
		return err
	case <-ctx.Done():
	}
	ctx, anuluj := context.WithTimeout(context.Background(), 8*time.Second)
	defer anuluj()
	return serwer.Shutdown(ctx)
}

func main() {
	if err := uruchom(); err != nil {
		fmt.Fprintln(os.Stderr, "Błąd:", err)
		os.Exit(1)
	}
}
