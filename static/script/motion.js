const saved = {
  get(key) {
    try {
      return JSON.parse(localStorage.getItem(key));
    } catch {
      return null;
    }
  },
  set(key, value) {
    try {
      localStorage.setItem(key, JSON.stringify(value));
    } catch {}
  },
};

(() => {
  const system = matchMedia("(prefers-reduced-motion: reduce)");
  const isCalm = () => saved.get("emojix-calm") ?? system.matches;

  function show() {
    const calm = isCalm();
    document.documentElement.classList.toggle("is-calm", calm);
    for (const button of document.querySelectorAll("[data-calm]")) button.setAttribute("aria-pressed", String(!calm));
    document.dispatchEvent(new CustomEvent("calmchange"));
  }

  document.addEventListener("click", ({ target }) => {
    if (!target.closest("[data-calm]")) return;
    saved.set("emojix-calm", !isCalm());
    show();
  });
  document.addEventListener("htmx:load", ({ target }) => {
    if (target.querySelector("[data-calm]")) show();
  });
  system.addEventListener("change", show);
  show();
})();
