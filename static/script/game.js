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

let serverClockAhead = 0;
const serverNow = () => Date.now() + serverClockAhead;

function showGame(root) {
  serverClockAhead = Number(root.dataset.now ?? Date.now()) - Date.now();
  const mustPickNow = root.querySelector(".word-option");
  if (mustPickNow) document.getElementById("profile-dialog")?.close();
  runTimer(root);
}

function runTimer(root) {
  const bar = root.querySelector(".turn-timer-bar");
  if (!bar) return;
  const track = root.querySelector(".turn-timer");
  const text = root.querySelector(".turn-timer-text");
  const start = Number(bar.dataset.start);
  const duration = Number(bar.dataset.duration);

  function update() {
    const left = Math.max(0, start + duration - serverNow());
    const share = left / duration;
    bar.style.width = `${share * 100}%`;
    bar.style.backgroundColor = `var(--ui-${share > 0.5 ? "green" : share > 0.25 ? "yellow" : "red"})`;
    const seconds = Math.ceil(left / 1000);
    if (track.getAttribute("aria-valuenow") !== String(seconds)) {
      track.setAttribute("aria-valuenow", seconds);
      text.textContent = `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`;
    }
    if (left > 0 && root.isConnected) setTimeout(update, Math.min(250, duration / 200));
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
  button.classList.toggle("is-copied", copied);
  setTimeout(() => {
    button.textContent = "Copy link";
    button.classList.remove("is-copied");
  }, 1500);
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

htmx.config.timeout = 10_000;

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
