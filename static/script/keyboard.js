(() => {
  const root = document.documentElement;
  const viewport = window.visualViewport;
  const isTouch = matchMedia("(pointer: coarse)");
  const isTextBox = (element) => element?.matches("#say-input, .picker-search");

  let width = 0;
  let tallest = 0;
  function fit() {
    if (!viewport || viewport.scale > 1.01) return;
    if (width !== innerWidth) [width, tallest] = [innerWidth, 0];
    tallest = Math.max(tallest, viewport.height);
    const isKeyboardUp = viewport.height < tallest * 0.8;
    root.classList.toggle("is-typing", isTouch.matches && isKeyboardUp && isTextBox(document.activeElement));
    root.style.setProperty("--shell-height", `${viewport.height}px`);
    root.style.setProperty("--shell-top", `${viewport.offsetTop}px`);
  }

  const fitSoon = () => requestAnimationFrame(fit);
  for (const event of ["resize", "scroll"]) viewport?.addEventListener(event, fit);
  for (const event of ["focusin", "focusout", "htmx:load"]) document.addEventListener(event, fitSoon);
  fit();
})();
