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
