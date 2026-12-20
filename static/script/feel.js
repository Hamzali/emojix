// Sounds, vibration and small celebrations. Several phones lie in one room, so
// each of them reacts only to what concerns its own player. The page says what
// that is (data-moment on .root); every moment is felt once, however often the
// page is redrawn, reloaded or reconnected.
(() => {
  // [Hz, start, length], times in seconds
  const TUNES = {
    turn: [[523, 0, 0.2], [659, 0.15, 0.2], [784, 0.3, 0.45], [523, 0.9, 0.2], [659, 1.05, 0.2], [784, 1.2, 0.6]],
    got: [[659, 0, 0.12], [988, 0.1, 0.35]],
    won: [[523, 0, 0.15], [659, 0.14, 0.15], [784, 0.28, 0.15], [1047, 0.42, 0.3], [784, 0.7, 0.15], [1047, 0.84, 0.7]],
    hurry: [[440, 0, 0.07], [440, 0.3, 0.07], [440, 0.6, 0.07]],
  };
  const BUZZES = { turn: [250, 120, 250, 120, 250], got: [80], won: [100, 60, 100, 60, 300] };
  const CELEBRATION_MS = 2200; // as long as the animations in feel.css
  const PIECES = 18;

  const store = {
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
      } catch {
        // Private mode or full storage: it lasts until the page is closed.
      }
    },
  };

  // ── sound ────────────────────────────────────────────────
  let muted = store.get("emojix-muted") === true;
  let audio;
  let unlocked = false;
  let silence; // timer
  let silentAt = 0;

  // The browser wakes it up now, or only once the player has touched the page.
  const wake = () => {
    audio ??= new AudioContext();
    return audio.resume();
  };
  // A running context keeps the CPU busy, also while nothing is played.
  const sleepIn = (ms) => {
    if (Date.now() + ms < silentAt) return; // a tune is playing
    silentAt = Date.now() + ms;
    clearTimeout(silence);
    silence = setTimeout(() => audio.suspend().catch(() => {}), ms);
  };

  async function play(name) {
    if (muted || !TUNES[name]) return;
    try {
      const asked = Date.now();
      await wake();
      // Allowed only now, by a later touch: too late to make sense.
      if (muted || Date.now() - asked > 1000) return sleepIn(0);
      const begin = audio.currentTime + 0.03;
      let end = 0;
      for (const [pitch, start, length] of TUNES[name]) {
        const tone = audio.createOscillator();
        const volume = audio.createGain();
        tone.type = "triangle";
        tone.frequency.value = pitch;
        volume.gain.setValueAtTime(0, begin + start);
        volume.gain.linearRampToValueAtTime(name === "hurry" ? 0.15 : 0.35, begin + start + 0.015);
        volume.gain.exponentialRampToValueAtTime(0.001, begin + start + length);
        tone.connect(volume).connect(audio.destination);
        tone.start(begin + start);
        tone.stop(begin + start + length);
        end = Math.max(end, start + length);
      }
      sleepIn(end * 1000 + 300);
    } catch {
      // No sound here: the page shows everything as well.
    }
  }

  // Phones allow sound only after a touch, and take it back after a call.
  const unlock = () => {
    if (muted || (unlocked && audio.state !== "interrupted")) return;
    try {
      wake().then(() => {
        unlocked = true;
        sleepIn(1000);
      }, () => {});
    } catch {
      // see play
    }
  };
  for (const touch of ["pointerup", "keydown"]) document.addEventListener(touch, unlock, true);

  const showMute = () => {
    document.documentElement.classList.toggle("is-muted", muted);
    for (const button of document.querySelectorAll("[data-mute]")) button.setAttribute("aria-pressed", String(!muted));
  };
  document.addEventListener("click", (event) => {
    if (!event.target.closest("[data-mute]")) return;
    muted = !muted;
    store.set("emojix-muted", muted);
    showMute();
    if (muted) audio?.suspend().catch(() => {});
    else play("got");
  });

  // ── moments ──────────────────────────────────────────────
  let felt = store.get("emojix-felt");
  if (!Array.isArray(felt)) felt = [];
  let latest = { key: "", at: 0 };
  let drawn; // the .root that was handled last
  let recapped; // the turn whose recap was brought into view, once
  let hurry; // timer

  // To the top, with the phone's keyboard out of the way, unless it is in use.
  function bringIntoView() {
    const box = document.getElementById("say-input");
    if (box && box.value !== "") return;
    if (box && matchMedia("(pointer: coarse)").matches) box.blur();
    scrollTo(0, 0);
  }

  // elapsed lets a redraw go on where the last page was.
  function celebrate(root, moment, elapsed) {
    root.style.setProperty("--elapsed", `-${elapsed}ms`);
    root.classList.add("is-celebrating");
    if (moment === "turn") return;
    const confetti = document.createElement("div");
    confetti.className = "confetti";
    confetti.setAttribute("aria-hidden", "true");
    for (let i = 0; i < PIECES; i++) {
      const piece = document.createElement("i");
      // Spread evenly, but not in a visible pattern.
      piece.style.cssText = `--x:${((i + 0.5) * 100) / PIECES}%;--y:${(i * 37) % 90}%;--wait:${(i * 7) % 5}`;
      confetti.append(piece);
    }
    root.querySelector(".stage").append(confetti);
  }

  function draw() {
    showMute();
    const root = document.querySelector(".root");
    if (!root || root === drawn) return;
    drawn = root;

    const { moment, momentId } = root.dataset;
    if (moment) {
      const key = `${moment}:${momentId}`;
      if (!felt.includes(key)) {
        felt = [...felt, key].slice(-20);
        store.set("emojix-felt", felt);
        latest = { key, at: Date.now() };
        play(moment);
        if (BUZZES[moment]) navigator.vibrate?.(BUZZES[moment]);
        if (moment !== "got") bringIntoView();
      }
      const elapsed = Date.now() - latest.at;
      if (latest.key === key && elapsed < CELEBRATION_MS) celebrate(root, moment, elapsed);
    }

    const recap = root.querySelector("#recap");
    const story = recap?.dataset.story ?? root.dataset.turn;
    if (recap && recapped !== story) {
      recapped = story;
      bringIntoView();
    }

    clearTimeout(hurry);
    const bar = root.querySelector(".turn-timer-bar");
    if (root.dataset.hurry && bar) {
      const length = Number(bar.dataset.duration);
      const wait = Number(bar.dataset.start) + length - Math.min(10_000, length / 4) - serverNow(); // see game.gohtml
      if (wait > 0) hurry = setTimeout(play, wait, "hurry");
    }
  }

  // ── reactions ────────────────────────────────────────────
  const REACTION_MS = 2400; // as long as the animation in feel.css
  const MAX_REACTIONS = 10; // on the screen at once
  const LANES = [2, 76, 14, 88, 8, 82]; // %, at the sides: the middle is for reading
  let lane = 0;
  document.addEventListener("htmx:load", ({ target }) => {
    if (!target.matches?.(".reaction")) return;
    while (target.parentElement.childElementCount > MAX_REACTIONS) target.parentElement.firstElementChild.remove();
    target.style.setProperty("--x", `${LANES[lane++ % LANES.length]}%`);
    target.classList.add("is-flying");
    setTimeout(() => target.remove(), REACTION_MS);
  });

  showMute();
  document.addEventListener("htmx:load", draw);
})();
