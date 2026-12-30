package main

import (
	"fmt"
	"net"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Windows trzyma DNS osobno dla każdej karty sieciowej i osobno dla IPv4 i IPv6.
type rodzina struct {
	nazwa   string // dla netsh
	af      uint32
	nasz    string
	rejestr string
}

var (
	ipv4 = rodzina{"ipv4", windows.AF_INET, "127.0.0.1", `SYSTEM\CurrentControlSet\Services\Tcpip\Parameters\Interfaces\`}
	ipv6 = rodzina{"ipv6", windows.AF_INET6, "::1", `SYSTEM\CurrentControlSet\Services\Tcpip6\Parameters\Interfaces\`}
)

// Poprzednie ustawienia DNS: nazwa wartości to rodzina i karta, treść to serwery (pusta: automatycznie).
const kluczKopii = `SOFTWARE\Zatrzask\PoprzedniDNS`

type karta struct {
	guid     string
	indeks   uint32
	dziala   bool
	fizyczna bool // Ethernet, Wi-Fi albo modem komórkowy; bez VPN i tuneli
	dns      []string
}

func karty(r rodzina) ([]karta, error) {
	const flagi = windows.GAA_FLAG_SKIP_ANYCAST | windows.GAA_FLAG_SKIP_MULTICAST
	rozmiar := uint32(32 << 10)
	for range 4 {
		bufor := make([]uint64, rozmiar/8+1)
		a := (*windows.IpAdapterAddresses)(unsafe.Pointer(&bufor[0]))
		err := windows.GetAdaptersAddresses(r.af, flagi, 0, a, &rozmiar)
		if err == windows.ERROR_BUFFER_OVERFLOW {
			continue
		}
		if err != nil {
			if err == windows.ERROR_NO_DATA {
				return nil, nil
			}
			return nil, err
		}
		var wynik []karta
		for ; a != nil; a = a.Next {
			k := karta{
				guid: windows.BytePtrToString(a.AdapterName), indeks: a.IfIndex,
				dziala:   a.OperStatus == windows.IfOperStatusUp,
				fizyczna: slices.Contains([]uint32{windows.IF_TYPE_ETHERNET_CSMACD, windows.IF_TYPE_IEEE80211, 243, 244}, a.IfType),
			}
			if r.af == windows.AF_INET6 {
				k.indeks = a.Ipv6IfIndex
			}
			for d := a.FirstDnsServerAddress; d != nil; d = d.Next {
				if ip := d.Address.IP(); (ip.To4() != nil) == (r.af == windows.AF_INET) {
					k.dns = append(k.dns, ip.String())
				}
			}
			wynik = append(wynik, k)
		}
		return wynik, nil
	}
	return nil, windows.ERROR_BUFFER_OVERFLOW
}

// pilnowanie ustawia nasz DNS na działających kartach, także na podłączonych później.
type pilnowanie struct {
	rodziny []rodzina
	proby   map[string]time.Time // ostatnia próba dla karty; ponawiamy najwyżej co minutę
}

func (p *pilnowanie) sprawdz() {
	for _, r := range p.rodziny {
		lista, err := karty(r)
		if err != nil {
			zapiszBlad("lista kart: %v", err)
			continue
		}
		for _, k := range lista {
			id := r.nazwa + " " + k.guid
			if !k.dziala || !k.fizyczna || k.indeks == 0 || slices.Equal(k.dns, []string{r.nasz}) || time.Since(p.proby[id]) < time.Minute {
				continue
			}
			p.proby[id] = time.Now()
			err := zapamietajDNS(r, k)
			if err == nil {
				err = netsh("interface", r.nazwa, "set", "dnsservers", "name="+strconv.Itoa(int(k.indeks)), "source=static", "address="+r.nasz, "validate=no")
			}
			if err != nil {
				zapiszBlad("ustawienie DNS (%s): %v", id, err)
			}
		}
	}
}

func zapamietajDNS(r rodzina, k karta) error {
	kopia, _, err := registry.CreateKey(registry.LOCAL_MACHINE, kluczKopii, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer kopia.Close()
	nazwa := r.nazwa + " " + k.guid
	if _, _, err := kopia.GetStringValue(nazwa); err == nil {
		return nil // pierwsza kopia jest tą właściwą
	}
	stare := ""
	if s, err := registry.OpenKey(registry.LOCAL_MACHINE, r.rejestr+k.guid, registry.QUERY_VALUE); err == nil {
		stare, _, _ = s.GetStringValue("NameServer") // puste, gdy serwery przydziela sieć
		s.Close()
	}
	if stare == r.nasz {
		stare = ""
	}
	return kopia.SetStringValue(nazwa, stare)
}

// przywrocDNS cofa wszystko, co zmieniło pilnowanie. Można ją bezpiecznie wywołać kilka razy.
func przywrocDNS() error {
	kopia, err := registry.OpenKey(registry.LOCAL_MACHINE, kluczKopii, registry.QUERY_VALUE|registry.SET_VALUE)
	if err == registry.ErrNotExist {
		return nil
	}
	if err != nil {
		return err
	}
	defer kopia.Close()
	nazwy, err := kopia.ReadValueNames(-1)
	if err != nil {
		return err
	}
	var pierwszy error
	for _, r := range []rodzina{ipv4, ipv6} {
		lista, _ := karty(r)
		for _, nazwa := range nazwy {
			guid, nasza := strings.CutPrefix(nazwa, r.nazwa+" ")
			if !nasza {
				continue
			}
			stare, _, err := kopia.GetStringValue(nazwa)
			if err != nil {
				continue
			}
			i := slices.IndexFunc(lista, func(k karta) bool { return k.guid == guid && k.indeks != 0 })
			if i >= 0 {
				err = przywrocKarte(r, lista[i].indeks, stare)
			}
			if i < 0 || err != nil { // karta odłączona: zostaje sam wpis w rejestrze
				err = wpiszDoRejestru(r, guid, stare)
			}
			if err == nil || err == registry.ErrNotExist {
				kopia.DeleteValue(nazwa)
			} else if pierwszy == nil {
				pierwszy = err
			}
		}
	}
	return pierwszy
}

func przywrocKarte(r rodzina, indeks uint32, stare string) error {
	nazwa := "name=" + strconv.Itoa(int(indeks))
	serwery := strings.FieldsFunc(stare, func(z rune) bool { return z == ',' || z == ' ' })
	if len(serwery) == 0 {
		return netsh("interface", r.nazwa, "set", "dnsservers", nazwa, "source=dhcp")
	}
	if err := netsh("interface", r.nazwa, "set", "dnsservers", nazwa, "source=static", "address="+serwery[0], "validate=no"); err != nil {
		return err
	}
	for i, s := range serwery[1:] {
		if net.ParseIP(s) != nil {
			netsh("interface", r.nazwa, "add", "dnsservers", nazwa, "address="+s, "index="+strconv.Itoa(i+2), "validate=no")
		}
	}
	return nil
}

func wpiszDoRejestru(r rodzina, guid, stare string) error {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, r.rejestr+guid, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue("NameServer", stare)
}

func netsh(arg ...string) error { return systemowy("netsh.exe", arg...) }

func systemowy(program string, arg ...string) error {
	katalog, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	if wynik, err := exec.Command(filepath.Join(katalog, program), arg...).CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", program, err, strings.TrimSpace(string(wynik)))
	}
	return nil
}
