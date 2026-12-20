(() => {
  const root = () => document.querySelector(".root");

  let lock;
  let isAsking = false;
  async function keepScreenOnWhilePlaying() {
    if (!navigator.wakeLock || isAsking) return;
    const isWanted = () => document.visibilityState === "visible" && root()?.matches("[data-playing]");
    isAsking = true;
    try {
      if (isWanted() && (!lock || lock.released)) lock = await navigator.wakeLock.request("screen");
      if (!isWanted()) await lock?.release();
    } catch {
    } finally {
      isAsking = false;
    }
  }

  const MAY_HAVE_LOST_STREAM_UNNOTICED_MS = 5_000;
  let stream;
  let awaySince = 0;
  for (const type of ["htmx:sseOpen", "htmx:sseError"]) {
    document.addEventListener(type, (event) => (stream = event.detail.source));
  }
  const isStreamDown = () => stream && stream.readyState !== EventSource.OPEN;

  function redraw() {
    if (root()?.matches("[sse-connect]")) htmx.trigger(".redraw", "retry");
  }

  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "hidden") {
      awaySince = Date.now();
    } else if (awaySince) {
      if (isStreamDown() || Date.now() - awaySince >= MAY_HAVE_LOST_STREAM_UNNOTICED_MS) redraw();
      awaySince = 0;
    }
    keepScreenOnWhilePlaying();
  });
  addEventListener("pageshow", (event) => event.persisted && redraw());
  document.addEventListener("htmx:load", keepScreenOnWhilePlaying);
})();
