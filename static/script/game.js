let serverClockAhead = 0;
const serverNow = () => Date.now() + serverClockAhead;

function showGame(root) {
  serverClockAhead = Number(root.dataset.now ?? Date.now()) - Date.now();
  const mustPickNow = root.querySelector(".word-option");
  if (mustPickNow) document.getElementById("profile-dialog")?.close();
  showThemeColor(root);
  runTimer(root);
}

function showThemeColor(root) {
  const color = root.matches(".is-between") ? "--green" : "--sky";
  document.querySelector("meta[name=theme-color]").content = getComputedStyle(root).getPropertyValue(color);
}

const HURRY_SECONDS = 10;

function runTimer(root) {
  const bar = root.querySelector(".turn-timer-bar");
  if (!bar) return;
  const track = root.querySelector(".turn-timer");
  const text = root.querySelector(".turn-timer-text");
  const spoken = root.querySelector(".turn-timer-spoken");
  const start = Number(bar.dataset.start);
  const duration = Number(bar.dataset.duration);

  function update() {
    const left = Math.max(0, start + duration - serverNow());
    const seconds = Math.ceil(left / 1000);
    if (track.getAttribute("aria-valuenow") !== String(seconds)) {
      track.setAttribute("aria-valuenow", seconds);
      text.textContent = `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`;
      root.classList.toggle("is-hurrying", seconds > 0 && seconds <= HURRY_SECONDS);
      if (spoken && seconds === HURRY_SECONDS) spoken.textContent = `${HURRY_SECONDS} seconds left`;
    }
    if (left > 0 && root.isConnected) setTimeout(update, 200);
  }
  update();
}

function copyText(text) {
  if (navigator.clipboard) return navigator.clipboard.writeText(text);
  const field = document.createElement("textarea");
  field.value = text;
  field.readOnly = true;
  field.style.cssText = "position:fixed;top:0;opacity:0;font-size:16px";
  document.body.append(field);
  field.select();
  field.setSelectionRange(0, text.length);
  const copied = document.execCommand("copy");
  field.remove();
  return copied ? Promise.resolve() : Promise.reject();
}

document.addEventListener("click", async (event) => {
  const button = event.target.closest("[data-copy-path]");
  if (!button) return;
  const copied = await copyText(location.origin + button.dataset.copyPath).then(
    () => true,
    () => false,
  );
  button.textContent = copied ? "Copied" : "Copy failed";
  setTimeout(() => (button.textContent = "Copy link"), 1500);
});

function openMenu(isOpen) {
  document.querySelector(".menu")?.classList.toggle("is-open", isOpen);
  document.querySelector(".menu-button")?.setAttribute("aria-expanded", String(isOpen));
}

document.addEventListener("click", ({ target }) => {
  const isInside = target.closest(".menu");
  const opensDialog = target.closest("[aria-haspopup=dialog]");
  if (target.closest(".menu-button")) openMenu(!document.querySelector(".menu.is-open"));
  else if (!isInside || opensDialog) openMenu(false);
});
document.addEventListener("keydown", ({ key }) => {
  if (key !== "Escape" || !document.querySelector(".menu.is-open")) return;
  openMenu(false);
  document.querySelector(".menu-button").focus();
});

const UNREACHABLE = "Can't reach the server. Try again.";

function showNote(form, text, ms, kind = "") {
  const note = form.querySelector(".guess-flash");
  if (!note) return;
  note.hidden = false;
  note.className = `guess-flash ${kind}`;
  note.textContent = text;
  clearTimeout(note.timer);
  note.timer = setTimeout(() => hideNote(form), ms);
}

function hideNote(form) {
  const note = form.querySelector(".guess-flash");
  if (!note) return;
  note.textContent = "";
  note.hidden = true;
}

document.addEventListener("rejected", (event) => showNote(event.target, event.detail.message, 4000));

let redrawTimer;
function redrawSoon(redraw) {
  clearTimeout(redrawTimer);
  redrawTimer = setTimeout(() => redraw.isConnected && htmx.trigger(redraw, "retry"), 1000);
}

function requestFailed({ target }) {
  if (target.matches(".redraw")) redrawSoon(target);
  else showNote(target, UNREACHABLE, 8000);
}
document.addEventListener("htmx:sendError", requestFailed);
document.addEventListener("htmx:timeout", requestFailed);
document.addEventListener("htmx:responseError", (event) => {
  if (event.detail.xhr.status >= 500) requestFailed(event);
});

let streamWasRefused = false;
document.addEventListener("htmx:sseError", async (event) => {
  if (event.detail.source.readyState !== EventSource.CLOSED) return;
  streamWasRefused = true;
  const rejoined = await fetch(location.href).then(
    (res) => res.status < 500,
    () => false,
  );
  if (rejoined) location.reload();
});
document.addEventListener("htmx:sseOpen", () => {
  if (streamWasRefused) htmx.trigger(".redraw", "retry");
  streamWasRefused = false;
});
