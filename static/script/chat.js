(() => {
  const sayForm = () => document.querySelector(".say-form");
  const isSayForm = (event) => event.target.matches(".say-form");
  const outbox = { waiting: [], sending: null, lost: [] };

  document.addEventListener("htmx:load", ({ target }) => {
    const { id } = target.dataset ?? {};
    if (id && document.querySelectorAll(`.msg[data-id="${id}"]`).length > 1) target.remove();
  });

  const NEAR_THE_END = 40;
  let followsAlong = true;
  let lastTop = 0;
  let unread = 0;
  const list = () => document.getElementById("messages");
  const isAtTheEnd = (box) => box.scrollHeight - box.scrollTop - box.clientHeight < NEAR_THE_END;

  function showUnread() {
    const button = document.querySelector(".unread");
    if (!button) return;
    button.hidden = unread === 0;
    button.textContent = `${unread} new`;
  }

  function goToTheEnd() {
    const box = list();
    if (box) box.scrollTop = box.scrollHeight;
    followsAlong = true;
    unread = 0;
    showUnread();
  }

  document.addEventListener(
    "scroll",
    ({ target }) => {
      if (target.id !== "messages") return;
      const wentUp = target.scrollTop < lastTop;
      lastTop = target.scrollTop;
      if (isAtTheEnd(target)) followsAlong = true;
      else if (wentUp) followsAlong = false;
      if (followsAlong) unread = 0;
      showUnread();
    },
    true,
  );
  document.addEventListener("click", ({ target }) => {
    if (target.closest(".unread")) goToTheEnd();
  });

  const whenResized = new ResizeObserver(() => followsAlong && goToTheEnd());
  document.addEventListener("htmx:load", ({ target }) => {
    if (!target.isConnected) return;
    if (target.matches?.(".msg")) {
      target.classList.add("is-new");
      if (followsAlong || target.matches(".is-me")) return goToTheEnd();
      unread++;
      showUnread();
    } else if (list() && target.contains(list())) {
      whenResized.disconnect();
      whenResized.observe(list());
      goToTheEnd();
    }
  });

  document.addEventListener("htmx:beforeRequest", (event) => {
    if (!isSayForm(event)) hideNote(event.target);
  });
  document.addEventListener("wrongguess", ({ target }) => {
    const noNoteIsBeingRead = target.querySelector(".guess-flash")?.hidden;
    if (noNoteIsBeingRead) showNote(target, "Nope", 1200);
  });
  document.addEventListener("closeguess", ({ target }) => showNote(target, "So close!", 4000, "is-close"));
  document.addEventListener("wordyguess", ({ target }) =>
    showNote(target, "So close! Type only the answer.", 4000, "is-close"),
  );
  document.addEventListener("notaguess", ({ target }) => {
    const { words } = target.dataset;
    showNote(target, `Posted as chat. The answer has ${words} word${words === "1" ? "" : "s"}.`, 4000);
  });

  function turnGuessedIn(form, text) {
    const words = text.trim().replace(/^(the|an?)\s+/i, "").split(/\s+/).length;
    return words <= Number(form.dataset.words ?? 0) ? form.dataset.turn : "";
  }
  const isOutdated = (turn) => turn && turn !== sayForm()?.dataset.turn;

  const newLineID = () =>
    Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) => byte.toString(16).padStart(2, "0")).join("");

  function sendNext() {
    if (outbox.sending) return;
    const form = sayForm();
    outbox.waiting = form ? outbox.waiting.filter((line) => !isOutdated(line.turn)) : [];
    const [line] = outbox.waiting;
    if (!line || form.dataset.solved) return;
    outbox.sending = line;
    htmx.trigger(form, "send");
    const htmxKnowsTheForm = line.sent;
    if (htmxKnowsTheForm) outbox.waiting.shift();
    else outbox.sending = null;
  }

  function giveBack(line) {
    const form = sayForm();
    if (!form || isOutdated(line.turn)) return;
    const box = form.elements.content;
    const note = form.querySelector(".guess-flash");
    if (note.hidden) showNote(form, UNREACHABLE, 8000);
    if (box.value === "") {
      box.value = line.text;
      box.dataset.turn = line.turn;
      box.dataset.line = line.id;
    } else {
      outbox.lost.push(line.text);
    }
    if (outbox.lost.length) note.textContent += ` Not sent: ${outbox.lost.map((text) => `“${text}”`).join(", ")}`;
  }

  document.addEventListener("input", ({ target }) => {
    if (target.id !== "say-input") return;
    target.dataset.turn = turnGuessedIn(target.form, target.value);
    target.dataset.line = "";
  });

  document.addEventListener("htmx:load", ({ target }) => {
    const form = sayForm();
    if (form && target.contains(form)) {
      const box = form.elements.content;
      box.placeholder = form.dataset.placeholder;
      if (isOutdated(box.dataset.turn)) box.value = box.dataset.turn = "";
      if (form.dataset.words && document.activeElement === document.body) box.focus({ preventScroll: true });
    }
    sendNext();
  });

  document.addEventListener("mousedown", (event) => {
    const isTyping = document.activeElement?.id === "say-input";
    if (isTyping && event.target.closest(".say-form button")) event.preventDefault();
  });

  document.addEventListener("submit", (event) => {
    if (!isSayForm(event)) return;
    event.preventDefault();
    const form = event.target;
    const box = form.elements.content;
    box.focus();
    if (box.value.trim() === "") return;
    outbox.waiting.push({ id: box.dataset.line || newLineID(), text: box.value, turn: turnGuessedIn(form, box.value) });
    box.value = box.dataset.turn = box.dataset.line = "";
    if (!outbox.sending) {
      outbox.lost = [];
      hideNote(form);
    }
    sendNext();
  });

  document.addEventListener("htmx:configRequest", (event) => {
    if (!isSayForm(event)) return;
    event.detail.parameters.content = outbox.sending.text;
    event.detail.parameters.id = outbox.sending.id;
  });

  document.addEventListener("htmx:beforeSend", (event) => {
    if (!isSayForm(event)) return;
    const { xhr } = event.detail;
    const line = outbox.sending;
    line.sent = true;
    xhr.addEventListener("loadend", () => {
      outbox.sending = null;
      const accepted = xhr.status >= 200 && xhr.status < 300;
      const shownOnTheOldBoard = !event.target.isConnected;
      if (!accepted) giveBack(line);
      else if (shownOnTheOldBoard) htmx.swap("#messages", xhr.responseText, { swapStyle: "beforeend" });
      sendNext();
    });
  });

  document.addEventListener("guessed", ({ target }) => {
    const plain = (text) => text.trim().toLowerCase();
    const answer = plain(outbox.sending?.text ?? "");
    const isDoubleTap = (line) => plain(line.text) === answer;
    outbox.waiting = outbox.waiting.filter((line) => !isDoubleTap(line));
    for (const line of outbox.waiting) line.turn = "";
    if (!target.matches(".say-form") || !target.isConnected) return;
    target.dataset.solved = "1";
    delete target.dataset.words;
    target.elements.content.dataset.turn = "";
  });
})();
