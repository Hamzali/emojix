setInterval(() => {
  const note = document.querySelector(".idle-note[data-warn]");
  if (!note || serverNow() < Number(note.dataset.warn)) return;
  note.querySelector(".idle-tip").hidden = true;
  note.querySelector(".idle-warning").hidden = false;
  note.querySelector(".idle-left").textContent = Math.max(0, Math.ceil((note.dataset.end - serverNow()) / 1000));
}, 250);
