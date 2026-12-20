// Warns a teller who has not sent an emoji yet that the turn is about to end.
// The note is in game-hint-def.gohtml and goes away with the first emoji.
setInterval(() => {
  const note = document.querySelector(".idle-note");
  if (!note || Date.now() < Number(note.dataset.warn)) return;
  note.querySelector(".idle-tip").hidden = true;
  note.querySelector(".idle-warning").hidden = false;
  note.querySelector(".idle-left").textContent = Math.max(0, Math.ceil((note.dataset.end - Date.now()) / 1000));
}, 250);
