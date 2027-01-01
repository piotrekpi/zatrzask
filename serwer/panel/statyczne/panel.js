// Formularze z data-tytul pytają o potwierdzenie we własnym oknie.
const okno = document.getElementById("okno");
let czeka = null;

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

// Odliczanie wyjścia awaryjnego. Czas i tak sprawdza serwer.
const zegar = document.querySelector("[data-odlicz]");
if (zegar) {
  const koniec = Date.now() + zegar.dataset.odlicz * 1000;
  const tyka = () => {
    const s = Math.max(0, Math.ceil((koniec - Date.now()) / 1000));
    zegar.textContent = `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
    if (s > 0) return;
    clearInterval(odstep);
    location.replace("/wyjscie");
  };
  const odstep = setInterval(tyka, 500);
  tyka();
}
