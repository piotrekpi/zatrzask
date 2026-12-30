document.addEventListener("submit", (e) => {
  const pytanie = e.target.dataset.potwierdz;
  if (pytanie && !window.confirm(pytanie)) e.preventDefault();
});
