// Keeps a phone in the game: the screen stays on while turns are played, and a
// page that was away catches up at once.
(() => {
  const root = () => document.querySelector(".root");

  // ── screen ───────────────────────────────────────────────
  // Only over https, and not in every browser. A sleeping phone loses its
  // connection and then its seat.
  let lock;
  let asking = false;
  async function updateLock() {
    if (!navigator.wakeLock || asking) return;
    const wanted = () => document.visibilityState === "visible" && root()?.matches("[data-playing]");
    asking = true;
    try {
      // Browsers release it themselves when the page is hidden.
      if (wanted() && (!lock || lock.released)) lock = await navigator.wakeLock.request("screen");
      if (!wanted()) await lock?.release();
    } catch {
      // Refused, e.g. to save the battery. The next redraw asks again.
    } finally {
      asking = false;
    }
  }

  // ── live updates ─────────────────────────────────────────
  // Phones cut the connection of a page that is away, often without telling it,
  // and the browser's own retry takes seconds. After a look at another app that
  // was too short for this, only a connection known to be down counts.
  const LONG_AWAY = 5_000;
  let stream;
  let awaySince = 0;
  for (const type of ["htmx:sseOpen", "htmx:sseError"]) {
    document.addEventListener(type, (event) => (stream = event.detail.source));
  }
  function catchUp(long) {
    const down = stream && stream.readyState !== EventSource.OPEN;
    // A redraw brings the current game and connects anew, see game.gohtml. If it
    // fails it is repeated.
    if ((long || down) && root()?.matches("[sse-connect]")) htmx.trigger(".redraw", "retry");
  }

  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "hidden") {
      awaySince = Date.now();
    } else if (awaySince) {
      catchUp(Date.now() - awaySince >= LONG_AWAY);
      awaySince = 0;
    }
    updateLock();
  });
  // Back from the browser's copy of the page, which has no connections.
  addEventListener("pageshow", (event) => event.persisted && catchUp(true));
  document.addEventListener("htmx:load", updateLock);
})();
