// The teller's emoji picker. Every listener sits on the document, so it keeps
// working when htmx replaces .root. The picker markup is in game.gohtml.
(() => {
  const RECENT_MAX = 24;
  const RECENT_ENOUGH = 18; // about two rows on a phone; with fewer, open on the smileys
  const RECENT = "Recent";
  const TONES = ["", "🏻", "🏼", "🏽", "🏾", "🏿"];
  const TAB_ICONS = {
    [RECENT]: "🕘",
    "Smileys & Emotion": "😀",
    "People & Body": "🧑",
    "Animals & Nature": "🐻",
    "Food & Drink": "🍔",
    "Travel & Places": "🚗",
    Activities: "⚽",
    Objects: "💡",
    Symbols: "❤️",
    Flags: "🏁",
  };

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
      } catch {
        // Private mode or full storage: it just won't be remembered.
      }
    },
  };

  const picker = () => document.querySelector(".picker");
  const words = (text) =>
    text
      .toLowerCase()
      .normalize("NFD")
      .replace(/\p{M}/gu, "")
      .split(/[^\p{L}\p{N}]+/u)
      .filter(Boolean);

  let groups = []; // [{name, emoji: [{text, name, toned, nameWords, allWords}]}]
  const names = new Map(); // every emoji that can be sent, skin tones included
  let tone = TONES.includes(saved.get("emojix-tone")) ? saved.get("emojix-tone") : "";
  let tab = "";
  let picked = ""; // the search a pick emptied; its results stay to tap again

  let loading;
  function load() {
    loading ??= fetch("/emoji.json")
      .then((res) => (res.ok ? res.json() : Promise.reject(new Error(res.status))))
      .then((data) => {
        groups = data.groups.map((group) => ({
          name: group.name,
          emoji: group.emoji.map(([text, name, keywords, toned]) => {
            names.set(text, name);
            if (toned) TONES.slice(1).forEach((t) => names.set(toned.replaceAll("~", t), name));
            const nameWords = words(name);
            return { text, name, toned, nameWords, allWords: nameWords.concat(words(keywords)) };
          }),
        }));
      })
      .catch((err) => {
        loading = undefined; // the next attempt fetches again
        throw err;
      });
    return loading;
  }

  // ── drawing ──────────────────────────────────────────────
  const withTone = (e) => (tone && e.toned ? e.toned.replaceAll("~", tone) : e.text);

  function recents() {
    const list = saved.get("emojix-recent");
    return Array.isArray(list) ? list.filter((text) => names.has(text)) : [];
  }

  function showEmojis(texts, emptyText) {
    const grid = picker().querySelector(".picker-grid");
    const keys = texts.map((text, i) => {
      const key = document.createElement("button");
      key.type = "button";
      key.dataset.emoji = text;
      key.textContent = text;
      key.title = names.get(text);
      key.setAttribute("aria-label", names.get(text));
      key.tabIndex = i === 0 ? 0 : -1; // one tab stop, arrow keys inside
      return key;
    });
    if (keys.length === 0) {
      const note = document.createElement("p");
      note.className = "picker-empty";
      note.textContent = emptyText;
      keys.push(note);
    }
    grid.replaceChildren(...keys);
    grid.scrollTop = 0;
  }

  function draw() {
    const root = picker();
    const query = root.querySelector(".picker-search").value || picked;
    const searching = words(query).length > 0;
    root.querySelector("[data-tone]").textContent = "✋" + tone;
    root.querySelector(".picker-tabs").replaceChildren(
      ...[RECENT, ...groups.map((g) => g.name)].map((name) => {
        const button = document.createElement("button");
        button.type = "button";
        button.dataset.tab = name;
        button.textContent = TAB_ICONS[name] ?? name;
        button.title = name;
        button.setAttribute("aria-label", name);
        button.setAttribute("aria-pressed", String(!searching && name === tab));
        return button;
      }),
    );

    if (searching) {
      showEmojis(search(query).map(withTone), "No emoji found. Try another word.");
    } else if (tab === RECENT) {
      showEmojis(recents(), "Emojis you send show up here.");
    } else {
      showEmojis(groups.find((g) => g.name === tab).emoji.map(withTone));
    }
  }

  // Every typed word must start a word of the name or keywords. Whole words
  // and matches in the name come first.
  function search(query) {
    const run = (terms) => {
      const found = [];
      for (const e of groups.flatMap((g) => g.emoji)) {
        if (!terms.every((term) => e.allWords.some((w) => w.startsWith(term)))) continue;
        let score = e.nameWords.join(" ") === terms.join(" ") ? 4 : 0;
        for (const term of terms) {
          if (e.allWords.includes(term)) score += 2;
          if (e.nameWords.some((w) => w.startsWith(term))) score += 1;
        }
        found.push({ e, score });
      }
      return found.sort((a, b) => b.score - a.score).map((f) => f.e);
    };
    const terms = words(query);
    const found = run(terms);
    // "guns" and "buildings" should find what "gun" and "building" do.
    return found.length ? found : run(terms.map((t) => (t.length > 3 ? t.replace(/s$/, "") : t)));
  }

  async function setup() {
    const kept = before.turn === picker().dataset.turn ? before : {};
    if (before.turn !== picker().dataset.turn) picked = "";
    if (kept.query) picker().querySelector(".picker-search").value = kept.query;
    try {
      await load();
      if (!picker()) return;
      tab ||= recents().length >= RECENT_ENOUGH ? RECENT : groups[0].name;
      draw();
      picker().querySelector(".picker-grid").scrollTop = kept.scrolled ?? 0;
    } catch {
      const grid = picker()?.querySelector(".picker-grid");
      if (grid) grid.textContent = "Couldn't load the emojis. Reload the page to try again.";
    }
  }

  // ── sending ──────────────────────────────────────────────
  let statusTimer;
  function setStatus(text) {
    const status = picker()?.querySelector(".picker-status");
    if (!status) return;
    status.textContent = text;
    clearTimeout(statusTimer);
    statusTimer = setTimeout(() => (status.textContent = ""), 4000);
  }

  // One request at a time, so emojis land in the order they were tapped.
  let queue = Promise.resolve();
  function post(path, fields) {
    const root = picker();
    const url = root.dataset.hintUrl + path;
    queue = queue.then(async () => {
      let message = "";
      try {
        const res = await fetch(url, { method: "POST", body: new URLSearchParams(fields) });
        const body = await res.text();
        if (res.ok && !res.redirected) {
          if (root.isConnected) document.querySelector(".hint-board").innerHTML = body;
        } else {
          message = res.status >= 400 && res.status < 500 ? body.trim() : "Didn't send. Try again.";
        }
      } catch {
        message = "Didn't send. Check your connection.";
      }
      if (message && root.isConnected) setStatus(message);
    });
  }

  function send(text) {
    post("", { emoji: text });
    // Ready for the next word. The grid stays as it is until something is typed.
    const search = picker().querySelector(".picker-search");
    picked = search.value || picked;
    search.value = "";
    // The Recent tab is redrawn when opened, so keys don't move under a finger.
    saved.set("emojix-recent", [text, ...recents().filter((t) => t !== text)].slice(0, RECENT_MAX));
  }

  // ── input ────────────────────────────────────────────────
  document.addEventListener("click", (event) => {
    const button = event.target.closest?.(".picker button");
    if (!button) return;
    const { emoji, edit, tab: newTab, tone: toneButton } = button.dataset;
    if (emoji) {
      send(emoji);
    } else if (edit) {
      post(edit);
    } else if (newTab) {
      tab = newTab;
      picked = "";
      picker().querySelector(".picker-search").value = "";
      draw();
      picker().querySelector('[aria-pressed="true"]').focus();
    } else if (toneButton !== undefined) {
      tone = TONES[(TONES.indexOf(tone) + 1) % TONES.length];
      saved.set("emojix-tone", tone);
      draw();
    }
  });

  // Keep focus (and the phone keyboard) in the search box while tapping: the
  // layout depends on it, and shifting mid-tap would hit the wrong emoji.
  document.addEventListener("mousedown", (event) => {
    if (event.target.closest?.(".picker button") && document.activeElement?.matches(".picker-search")) {
      event.preventDefault();
    }
  });

  document.addEventListener("input", (event) => {
    if (!event.target.matches?.(".picker-search")) return;
    picked = "";
    if (groups.length) draw();
  });

  document.addEventListener("keydown", (event) => {
    const grid = picker()?.querySelector(".picker-grid");
    if (!grid || event.isComposing) return;

    if (event.target.matches(".picker-search")) {
      const first = grid.querySelector("button");
      if (event.key === "Enter" && first && words(event.target.value).length) {
        event.preventDefault();
        if (!event.repeat) send(first.dataset.emoji);
      } else if (event.key === "ArrowDown" && first) {
        event.preventDefault();
        first.focus();
      }
      return;
    }

    if (!grid.contains(event.target)) return;
    const keys = [...grid.querySelectorAll("button")];
    const at = keys.indexOf(event.target);
    const columns = getComputedStyle(grid).gridTemplateColumns.split(" ").length;
    const to = {
      ArrowLeft: at - 1,
      ArrowRight: at + 1,
      ArrowUp: at - columns,
      ArrowDown: at + columns,
      Home: 0,
      End: keys.length - 1,
    }[event.key];
    if (to === undefined) return;
    event.preventDefault();
    if (!keys[to]) return;
    event.target.tabIndex = -1;
    keys[to].tabIndex = 0;
    keys[to].focus();
  });

  // A redraw of .root within the turn keeps the search and the scroll position.
  // The open tab stays for the whole game, and htmx restores the focus.
  let before = {};
  document.addEventListener("htmx:beforeSwap", () => {
    const root = picker();
    if (!root) return;
    before = {
      turn: root.dataset.turn,
      query: root.querySelector(".picker-search").value,
      scrolled: root.querySelector(".picker-grid").scrollTop,
    };
  });

  // htmx fires this for the first page and for every swapped-in .root.
  document.addEventListener("htmx:load", (event) => {
    if (event.target.matches?.(".picker, :has(.picker)")) setup();
  });

  load().catch(() => {}); // warm the cache before this player's turn
})();
