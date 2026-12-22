(() => {
  const RECENT_MAX = 24;
  const SEARCH_MAX = 60;
  const TWO_ROWS_ON_A_PHONE = 18;
  const RECENT = "Recent";
  const TAB_ICONS = {
    [RECENT]: "⏰",
    "Smileys & Emotion": "🙂",
    "People & Body": "👋",
    "Animals & Nature": "🐻",
    "Food & Drink": "🍔",
    "Travel & Places": "🚗",
    Activities: "⚽",
    Objects: "💡",
    Symbols: "❤️",
    Flags: "🏴‍☠️",
  };

  const picker = () => document.querySelector(".picker");
  const words = (text) =>
    text
      .toLowerCase()
      .normalize("NFD")
      .replace(/\p{M}/gu, "")
      .split(/[^\p{L}\p{N}]+/u)
      .filter(Boolean);

  let groups = [];
  const names = new Map();
  let tab = "";
  let searchEmptiedByPick = "";

  let loading;
  function load() {
    loading ??= fetch("/emoji.json", { cache: "no-cache" })
      .then((res) => (res.ok ? res.json() : Promise.reject(new Error(res.status))))
      .then((data) => {
        groups = data.groups.map((group) => ({
          name: group.name,
          emoji: group.emoji.map(([text, name, keywords]) => {
            names.set(text, name);
            const nameWords = words(name);
            return { text, nameWords, allWords: nameWords.concat(words(keywords)) };
          }),
        }));
      })
      .catch((err) => {
        loading = undefined;
        throw err;
      });
    return loading;
  }

  function art(text) {
    const codepoints = [...text].map((char) => char.codePointAt(0).toString(16)).filter((code) => code !== "fe0f");
    return `<span class="emoji"><svg width="24" height="24" aria-hidden="true"><use href="${picker().dataset.sprite}#e${codepoints.join("-")}"/></svg></span>`;
  }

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
      key.innerHTML = art(text);
      key.title = names.get(text);
      key.setAttribute("aria-label", names.get(text));
      key.tabIndex = i === 0 ? 0 : -1;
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

  function addTabs(tabs) {
    tabs.append(
      ...[RECENT, ...groups.map((g) => g.name)].map((name) => {
        const button = document.createElement("button");
        button.type = "button";
        button.dataset.tab = name;
        button.innerHTML = art(TAB_ICONS[name]);
        button.title = name;
        button.setAttribute("aria-label", name);
        return button;
      }),
    );
  }

  function draw() {
    const root = picker();
    const query = root.querySelector(".picker-search").value || searchEmptiedByPick;
    const searching = words(query).length > 0;
    const tabs = root.querySelector(".picker-tabs");
    if (!tabs.childElementCount) addTabs(tabs);
    for (const button of tabs.children) button.setAttribute("aria-pressed", String(!searching && button.dataset.tab === tab));

    if (searching) {
      showEmojis(search(query).slice(0, SEARCH_MAX).map((e) => e.text), "No emoji found. Try another word.");
    } else if (tab === RECENT) {
      showEmojis(recents(), "Emojis you send show up here.");
    } else {
      showEmojis(groups.find((g) => g.name === tab).emoji.map((e) => e.text));
    }
  }

  function bestMatches(terms) {
    const found = [];
    for (const e of groups.flatMap((g) => g.emoji)) {
      if (!terms.every((term) => e.allWords.some((w) => w.startsWith(term)))) continue;
      const isWholeName = e.nameWords.join(" ") === terms.join(" ");
      let score = isWholeName ? 4 : 0;
      for (const term of terms) {
        const isWholeWord = e.allWords.includes(term);
        const isInName = e.nameWords.some((w) => w.startsWith(term));
        score += (isWholeWord ? 2 : 0) + (isInName ? 1 : 0);
      }
      found.push({ e, score });
    }
    return found.sort((a, b) => b.score - a.score).map((f) => f.e);
  }

  const singular = (word) => (word.length > 3 ? word.replace(/s$/, "") : word);

  function search(query) {
    const terms = words(query);
    const found = bestMatches(terms);
    return found.length ? found : bestMatches(terms.map(singular));
  }

  let isOpen = false;
  function open(wanted) {
    isOpen = wanted;
    picker().classList.toggle("is-open", isOpen);
    picker().closest(".root").classList.toggle("is-adding", isOpen);
    document.querySelector(".add-emoji").setAttribute("aria-expanded", String(isOpen));
  }

  function close() {
    open(false);
    document.querySelector(".add-emoji").focus({ preventScroll: true });
  }

  async function setup() {
    const isSameTurn = before.turn === picker().dataset.turn;
    const kept = isSameTurn ? before : {};
    if (!isSameTurn) searchEmptiedByPick = "";
    open(isSameTurn && isOpen);
    if (kept.query) picker().querySelector(".picker-search").value = kept.query;
    try {
      await load();
      if (!picker()) return;
      tab ||= recents().length >= TWO_ROWS_ON_A_PHONE ? RECENT : groups[0].name;
      draw();
      picker().querySelector(".picker-grid").scrollTop = kept.scrolled ?? 0;
    } catch {
      const grid = picker()?.querySelector(".picker-grid");
      if (grid) grid.textContent = "Couldn't load the emojis. Reload the page to try again.";
    }
  }

  let statusTimer;
  function setStatus(text) {
    const status = picker()?.querySelector(".picker-status");
    if (!status) return;
    status.textContent = text;
    clearTimeout(statusTimer);
    statusTimer = setTimeout(() => (status.textContent = ""), 4000);
  }

  let sentInOrder = Promise.resolve();
  function post(path, fields) {
    const root = picker();
    const url = root.dataset.hintUrl + path;
    sentInOrder = sentInOrder.then(async () => {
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
    const search = picker().querySelector(".picker-search");
    searchEmptiedByPick = search.value || searchEmptiedByPick;
    search.value = "";
    saved.set("emojix-recent", [text, ...recents().filter((t) => t !== text)].slice(0, RECENT_MAX));
  }

  document.addEventListener("click", (event) => {
    if (isOpen && picker() && event.target.closest?.(".messages")) return close();
    const button = event.target.closest?.(".picker button, .adding button");
    if (!button) return;
    const { emoji, edit, tab: newTab } = button.dataset;
    if (button.matches(".add-emoji")) {
      open(true);
      picker().querySelector('[aria-pressed="true"]')?.focus({ preventScroll: true });
    } else if (button.matches(".picker-close")) {
      close();
    } else if (emoji) {
      send(emoji);
    } else if (edit) {
      post(edit);
    } else if (newTab) {
      tab = newTab;
      searchEmptiedByPick = "";
      picker().querySelector(".picker-search").value = "";
      draw();
      picker().querySelector('[aria-pressed="true"]').focus();
    }
  });

  document.addEventListener("mousedown", (event) => {
    const isSearching = document.activeElement?.matches(".picker-search");
    if (isSearching && event.target.closest?.(".picker button")) event.preventDefault();
  });

  document.addEventListener("input", (event) => {
    if (!event.target.matches?.(".picker-search")) return;
    searchEmptiedByPick = "";
    if (groups.length) draw();
  });

  document.addEventListener("keydown", (event) => {
    const grid = picker()?.querySelector(".picker-grid");
    if (!grid || event.isComposing) return;
    if (event.key === "Escape" && isOpen) return close();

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

  document.addEventListener("htmx:load", (event) => {
    if (event.target.matches?.(".picker, :has(.picker)")) setup();
  });

  const loadBeforeMyTurn = () => load().catch(() => {});
  loadBeforeMyTurn();
})();
