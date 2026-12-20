(() => {
  const TUNES = {
    turn: [[523, 0, 0.2], [659, 0.15, 0.2], [784, 0.3, 0.45], [523, 0.9, 0.2], [659, 1.05, 0.2], [784, 1.2, 0.6]],
    got: [[659, 0, 0.12], [988, 0.1, 0.35]],
    won: [[523, 0, 0.15], [659, 0.14, 0.15], [784, 0.28, 0.15], [1047, 0.42, 0.3], [784, 0.7, 0.15], [1047, 0.84, 0.7]],
    hurry: [[440, 0, 0.07], [440, 0.3, 0.07], [440, 0.6, 0.07]],
  };
  const BUZZES = { turn: [250, 120, 250, 120, 250], got: [80], won: [100, 60, 100, 60, 300] };
  const CELEBRATION_MS = 2200;
  const PIECES = 18;

  let muted = saved.get("emojix-muted") === true;
  let audio;
  let unlocked = false;
  let suspendTimer;
  let silentAt = 0;

  const wakeOnceTouched = () => {
    audio ??= new AudioContext();
    return audio.resume();
  };
  const suspendIn = (ms) => {
    const isTunePlayingLonger = Date.now() + ms < silentAt;
    if (isTunePlayingLonger) return;
    silentAt = Date.now() + ms;
    clearTimeout(suspendTimer);
    suspendTimer = setTimeout(() => audio.suspend().catch(() => {}), ms);
  };

  async function play(name) {
    if (muted || !TUNES[name]) return;
    try {
      const asked = Date.now();
      await wakeOnceTouched();
      const isTooLate = Date.now() - asked > 1000;
      if (muted || isTooLate) return suspendIn(0);
      const begin = audio.currentTime + 0.03;
      let end = 0;
      for (const [hz, start, length] of TUNES[name]) {
        const tone = audio.createOscillator();
        const volume = audio.createGain();
        tone.type = "triangle";
        tone.frequency.value = hz;
        volume.gain.setValueAtTime(0, begin + start);
        volume.gain.linearRampToValueAtTime(name === "hurry" ? 0.15 : 0.35, begin + start + 0.015);
        volume.gain.exponentialRampToValueAtTime(0.001, begin + start + length);
        tone.connect(volume).connect(audio.destination);
        tone.start(begin + start);
        tone.stop(begin + start + length);
        end = Math.max(end, start + length);
      }
      suspendIn(end * 1000 + 300);
    } catch {}
  }

  const unlock = async () => {
    const isTakenBackByPhoneCall = audio?.state === "interrupted";
    if (muted || (unlocked && !isTakenBackByPhoneCall)) return;
    try {
      await wakeOnceTouched();
      unlocked = true;
      suspendIn(1000);
    } catch {}
  };
  for (const touch of ["pointerup", "keydown"]) document.addEventListener(touch, unlock, true);

  const showMute = () => {
    document.documentElement.classList.toggle("is-muted", muted);
    for (const button of document.querySelectorAll("[data-mute]")) button.setAttribute("aria-pressed", String(!muted));
  };
  document.addEventListener("click", (event) => {
    if (!event.target.closest("[data-mute]")) return;
    muted = !muted;
    saved.set("emojix-muted", muted);
    showMute();
    if (muted) audio?.suspend().catch(() => {});
    else play("got");
  });

  let felt = saved.get("emojix-felt");
  if (!Array.isArray(felt)) felt = [];
  let latest = { key: "", at: 0 };
  let drawnRoot;
  let storyInView;
  let hurryTimer;

  function scrollToTopUnlessTyping() {
    const box = document.getElementById("say-input");
    if (box && box.value !== "") return;
    const coversThePage = matchMedia("(pointer: coarse)").matches;
    if (coversThePage) box?.blur();
    scrollTo(0, 0);
  }

  function celebrate(root, moment, startedAgoMs) {
    root.style.setProperty("--elapsed", `-${startedAgoMs}ms`);
    root.classList.add("is-celebrating");
    if (moment === "turn") return;
    const confetti = document.createElement("div");
    confetti.className = "confetti";
    confetti.setAttribute("aria-hidden", "true");
    for (let i = 0; i < PIECES; i++) {
      const piece = document.createElement("i");
      const scattered = (step, range) => (i * step) % range;
      piece.style.cssText = `--x:${((i + 0.5) * 100) / PIECES}%;--y:${scattered(37, 90)}%;--wait:${scattered(7, 5)}`;
      confetti.append(piece);
    }
    root.querySelector(".stage").append(confetti);
  }

  function draw() {
    showMute();
    const root = document.querySelector(".root");
    if (!root || root === drawnRoot) return;
    drawnRoot = root;

    const { moment, momentId } = root.dataset;
    if (moment) {
      const key = `${moment}:${momentId}`;
      if (!felt.includes(key)) {
        felt = [...felt, key].slice(-20);
        saved.set("emojix-felt", felt);
        latest = { key, at: Date.now() };
        play(moment);
        if (BUZZES[moment]) navigator.vibrate?.(BUZZES[moment]);
        if (moment !== "got") scrollToTopUnlessTyping();
      }
      const elapsed = Date.now() - latest.at;
      if (latest.key === key && elapsed < CELEBRATION_MS) celebrate(root, moment, elapsed);
    }

    const recap = root.querySelector("#recap");
    const story = recap?.dataset.story ?? root.dataset.turn;
    if (recap && storyInView !== story) {
      storyInView = story;
      scrollToTopUnlessTyping();
    }

    clearTimeout(hurryTimer);
    const bar = root.querySelector(".turn-timer-bar");
    if ("hurry" in root.dataset && bar) {
      const length = Number(bar.dataset.duration);
      const wait = Number(bar.dataset.start) + length - Math.min(10_000, length / 4) - serverNow();
      if (wait > 0) hurryTimer = setTimeout(play, wait, "hurry");
    }
  }

  const REACTION_MS = 2400;
  const MAX_REACTIONS_ON_SCREEN = 10;
  const LANES_AT_THE_SIDES = [2, 76, 14, 88, 8, 82];
  let lane = 0;
  document.addEventListener("htmx:load", ({ target }) => {
    if (!target.matches?.(".reaction")) return;
    while (target.parentElement.childElementCount > MAX_REACTIONS_ON_SCREEN) target.parentElement.firstElementChild.remove();
    target.style.setProperty("--x", `${LANES_AT_THE_SIDES[lane++ % LANES_AT_THE_SIDES.length]}%`);
    target.style.setProperty("--flight", `${REACTION_MS}ms`);
    target.classList.add("is-flying");
    setTimeout(() => target.remove(), REACTION_MS);
  });

  showMute();
  document.addEventListener("htmx:load", draw);
})();
