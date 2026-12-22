(() => {
  const root = document.documentElement;
  const screen = window.visualViewport;
  const isTouch = matchMedia("(pointer: coarse)");
  const isTextBox = (element) => element?.matches("#say-input, .picker-search");

  function fit() {
    root.classList.toggle("is-typing", isTouch.matches && isTextBox(document.activeElement));
    if (!screen || screen.scale > 1.01) return;
    root.style.setProperty("--shell-height", `${screen.height}px`);
    root.style.setProperty("--shell-top", `${screen.offsetTop}px`);
  }

  const fitSoon = () => requestAnimationFrame(fit);
  for (const event of ["resize", "scroll"]) screen?.addEventListener(event, fit);
  for (const event of ["focusin", "focusout", "htmx:load"]) document.addEventListener(event, fitSoon);
  fit();
})();
