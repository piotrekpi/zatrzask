// Formularze z data-tytul pytają o potwierdzenie we własnym oknie.
const okno = document.getElementById("okno");
let czeka = null;

// Przed włączeniem pokaż, kiedy blokada się skończy i czym ją wyłączysz.
const wlaczanie = document.getElementById("wlaczanie");
const bezOdwrotu = wlaczanie?.elements.bez_odwrotu;
if (bezOdwrotu) {
  const { tytul, opis } = wlaczanie.dataset;
  const pola = wlaczanie.elements;
  const koniec = () => {
    if (pola.czas.value === "do") return pola.godzina.value;
    const t = new Date(Date.now() + pola.czas.value * 60000);
    return t.toLocaleTimeString("pl", { hour: "2-digit", minute: "2-digit", timeZone: "Europe/Warsaw" });
  };
  wlaczanie.addEventListener("change", (e) => {
    if (e.target === bezOdwrotu && bezOdwrotu.checked && !pola.czas.value) pola.czas.value = "60";
    if (e.target.name === "czas" && !pola.czas.value) bezOdwrotu.checked = false;
  });
  wlaczanie.addEventListener("submit", () => {
    const czas = pola.czas.value && `Skończy się sama o ${koniec()}. `;
    wlaczanie.dataset.tytul = bezOdwrotu.checked ? "Włączyć bez odwrotu?" : tytul;
    wlaczanie.dataset.opis = bezOdwrotu.checked ? `${czas}Wcześniej nie wyłączysz jej kartą ani wyjściem awaryjnym.` : czas + opis;
  });
}

document.addEventListener("submit", (e) => {
  const { tytul, opis, tak } = e.target.dataset;
  if (!tytul) return;
  e.preventDefault();
  czeka = e.target;
  document.getElementById("okno-tytul").textContent = tytul;
  document.getElementById("okno-opis").textContent = opis;
  okno.querySelector('[data-okno="tak"]').textContent = tak;
  okno.showModal();
});

okno.addEventListener("click", (e) => {
  const wybor = e.target.dataset.okno;
  if (wybor === "tak") czeka.submit();
  if (wybor || e.target === okno) okno.close();
});

document.addEventListener("click", async (e) => {
  const id = e.target.dataset.kopiuj;
  if (!id) return;
  const pole = document.getElementById(id);
  try {
    await navigator.clipboard.writeText(pole.value);
    e.target.textContent = "Skopiowano";
  } catch {
    pole.select(); // przeglądarka nie pozwala: zaznacz, żeby skopiować ręcznie
  }
});

// Kafelki serwisów: wyszukiwarka, zaznaczanie całej kategorii i przypisy tylko do zaznaczonych.
const szukaj = document.getElementById("szukaj");
if (szukaj) {
  const prosty = (t) => t.toLowerCase().normalize("NFD").replace(/[\u0300-\u036f]/g, "").replace(/ł/g, "l");
  const kategorie = [...document.querySelectorAll(".kategoria")];
  const wolne = (k) => [...k.querySelectorAll(".kafelek:not([hidden]) input[type=checkbox]:not(:disabled)")];
  const odswiez = () => {
    for (const k of kategorie) {
      const pola = wolne(k);
      const przycisk = k.querySelector("[data-zaznacz]");
      przycisk.hidden = pola.length < 2;
      przycisk.textContent = pola.every((p) => p.checked) ? "Odznacz wszystkie" : "Zaznacz wszystkie";
      for (const u of k.querySelectorAll("[data-usluga]")) {
        u.hidden = !k.querySelector(`input[type=checkbox][value="${u.dataset.usluga}"]`).checked;
      }
    }
  };
  document.querySelector(".szukanie").hidden = false;
  szukaj.addEventListener("input", () => {
    const co = prosty(szukaj.value.trim());
    for (const k of kategorie) {
      for (const f of k.querySelectorAll(".kafelek")) f.hidden = !prosty(f.textContent).includes(co);
      k.hidden = !k.querySelector(".kafelek:not([hidden])");
    }
    document.querySelector(".pusto").hidden = kategorie.some((k) => !k.hidden);
    odswiez();
  });
  szukaj.addEventListener("keydown", (e) => {
    if (e.key === "Enter") e.preventDefault(); // nie zapisuj profilu w trakcie szukania
  });
  for (const k of kategorie) {
    k.addEventListener("change", odswiez);
    k.querySelector("[data-zaznacz]").addEventListener("click", () => {
      const pola = wolne(k);
      const stan = !pola.every((p) => p.checked);
      for (const p of pola) p.checked = stan;
      odswiez();
    });
  }
  odswiez();
}

// Zegary: data-od liczy w górę, data-odlicz w dół i na końcu otwiera data-dokad. O czasie decyduje serwer.
const zegary = [...document.querySelectorAll("[data-od], [data-odlicz]")];
if (zegary.length) {
  const start = Date.now();
  const dwie = (n) => String(n).padStart(2, "0");
  const format = (s) => {
    const d = Math.floor(s / 86400), g = Math.floor(s / 3600) % 24, m = Math.floor(s / 60) % 60;
    return (d ? `${d} d ` : "") + (d || g ? `${g}:${dwie(m)}` : m) + `:${dwie(s % 60)}`;
  };
  const tyka = () => {
    const minelo = (Date.now() - start) / 1000;
    for (const z of zegary) {
      const { od, odlicz, dokad } = z.dataset;
      const s = Math.max(0, od ? Math.floor(+od + minelo) : Math.ceil(odlicz - minelo));
      z.textContent = format(s);
      if (!od && s === 0) {
        clearInterval(odstep);
        location.replace(dokad);
        return;
      }
    }
  };
  const odstep = setInterval(tyka, 500);
  tyka();
  // Po dłuższej przerwie stan mógł się zmienić na innym urządzeniu.
  document.addEventListener("visibilitychange", () => {
    if (!document.hidden && Date.now() - start > 60000) location.reload();
  });
}
