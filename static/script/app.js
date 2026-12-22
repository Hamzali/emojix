(() => {
  navigator.serviceWorker?.register("/sw.js").catch(() => {});

  const button = document.querySelector(".install");
  if (button) {
    let offer;
    addEventListener("beforeinstallprompt", (event) => {
      event.preventDefault();
      offer = event;
      button.hidden = false;
    });
    button.addEventListener("click", () => {
      button.hidden = true;
      offer.prompt();
    });
    const isIPhoneBrowser = navigator.standalone === false && navigator.maxTouchPoints > 1;
    document.querySelector(".install-on-iphone").hidden = !isIPhoneBrowser;
  }

  if (document.querySelector("[data-offline]")) {
    const goBack = () =>
      fetch("/healthz").then(
        ({ ok }) => ok && location.reload(),
        () => {},
      );
    addEventListener("online", goBack);
    setInterval(goBack, 4000);
  }
})();
