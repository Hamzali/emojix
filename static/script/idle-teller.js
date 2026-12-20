// Warns a teller who has not sent an emoji yet that the turn is about to end.
// The note is in game-hint-def.gohtml and goes away with the first emoji.
// serverNow is in game.gohtml.
setInterval(() => {
  const note = document.querySelector(".idle-note[data-warn]");
  if (!note || serverNow() < Number(note.dataset.warn)) return;
  note.querySelector(".idle-tip").hidden = true;
  note.querySelector(".idle-warning").hidden = false;
  note.querySelector(".idle-left").textContent = Math.max(0, Math.ceil((note.dataset.end - serverNow()) / 1000));
}, 250);
