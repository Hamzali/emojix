const GLYPHS = {
  "0": [76, "M76 20A38 64 0 1 0 0 20A38 64 0 1 0 76 20"],
  "1": [26, "M0 -24L26 -44V84"],
  "2": [74, "M4 -14Q6 -44 38 -44Q72 -44 72 -12Q72 10 4 84H74"],
  "3": [74, "M4 -32Q16 -44 36 -44Q70 -44 70 -14Q70 16 30 16", "M30 16Q74 16 74 50Q74 84 36 84Q12 84 0 70"],
  "4": [80, "M56 84V-44L0 48H80"],
  "5": [74, "M66 -44H12L8 14Q22 4 38 4Q74 4 74 44Q74 84 36 84Q12 84 0 70"],
  "6": [76, "M56 -44Q0 0 0 46", "M76 46A38 38 0 1 0 0 46A38 38 0 1 0 76 46"],
  "7": [70, "M0 -44H70L24 84"],
  "8": [74, "M68 -13A31 31 0 1 0 6 -13A31 31 0 1 0 68 -13", "M74 49A37 35 0 1 0 0 49A37 35 0 1 0 74 49"],
  "9": [76, "M76 -6A38 38 0 1 0 0 -6A38 38 0 1 0 76 -6", "M76 -6Q76 44 26 84"],
  "a": [80, "M80 42A40 42 0 1 0 0 42A40 42 0 1 0 80 42", "M80 0V84"],
  "b": [80, "M0 -44V84", "M80 42A40 42 0 1 0 0 42A40 42 0 1 0 80 42"],
  "c": [72, "M70 14A40 42 0 1 0 70 70"],
  "d": [80, "M80 42A40 42 0 1 0 0 42A40 42 0 1 0 80 42", "M80 -44V84"],
  "e": [80, "M6 44H80A40 42 0 1 0 66 74"],
  "f": [52, "M58 -36Q22 -52 22 -8V84", "M0 8H50"],
  "g": [80, "M80 42A40 42 0 1 0 0 42A40 42 0 1 0 80 42", "M80 0V90Q80 128 42 128Q18 128 6 116"],
  "h": [76, "M0 -44V84", "M0 40Q2 0 38 0Q76 0 76 40V84"],
  "ı": [0, "M0 0V84"],
  "i": [0, "M0 0V84", ["M0 -46h.01", 36]],
  "j": [28, "M28 0V92Q28 128 -6 124", ["M28 -46h.01", 36]],
  "k": [66, "M0 -44V84", "M62 0L4 50", "M22 40L66 84"],
  "l": [24, "M0 -44V56Q0 84 24 84"],
  "m": [132, "M0 84V0", "M0 40Q0 0 33 0Q66 0 66 40V84", "M66 40Q66 0 99 0Q132 0 132 40V84"],
  "n": [76, "M0 84V0", "M0 40Q0 0 38 0Q76 0 76 40V84"],
  "o": [84, "M84 42A42 42 0 1 0 0 42A42 42 0 1 0 84 42"],
  "p": [80, "M0 0V128", "M80 42A40 42 0 1 0 0 42A40 42 0 1 0 80 42"],
  "q": [80, "M80 42A40 42 0 1 0 0 42A40 42 0 1 0 80 42", "M80 0V128"],
  "r": [48, "M0 84V0", "M0 40Q0 0 50 4"],
  "s": [70, "M66 12Q52 0 36 0Q4 0 4 22Q4 40 36 43Q70 46 70 64Q70 84 36 84Q14 84 0 72"],
  "t": [56, "M24 -36V54Q24 84 56 82", "M0 4H54"],
  "u": [76, "M0 0V46Q0 84 38 84Q76 84 76 46V0", "M76 40V84"],
  "v": [72, "M0 0L36 84L72 0"],
  "w": [112, "M0 0L28 84L56 10L84 84L112 0"],
  "x": [72, "M0 0L72 84", "M72 0L0 84"],
  "y": [76, "M0 0L38 76", "M76 0L38 84L20 126"],
  "z": [70, "M0 0H68L0 84H70"],
  "!": [0, "M0 -44V34", ["M0 84h.01", 36]],
  "?": [66, "M0 -24Q4 -44 32 -44Q66 -44 66 -14Q66 6 34 18V34", ["M34 84h.01", 36]],
  ".": [0, ["M0 84h.01", 36]],
  ",": [0, ["M0 82Q2 98 -8 106", 30]],
  ":": [0, ["M0 6h.01", 32], ["M0 68h.01", 32]],
  "-": [36, "M0 42H36"],
  "'": [0, ["M0 -44V-26", 30]],
  "ç": [72, "M70 14A40 42 0 1 0 70 70", ["M40 90Q52 118 30 122", 20]],
  "ş": [70, "M66 12Q52 0 36 0Q4 0 4 22Q4 40 36 43Q70 46 70 64Q70 84 36 84Q14 84 0 72", ["M36 90Q48 118 26 122", 20]],
  "ğ": [80, "M80 42A40 42 0 1 0 0 42A40 42 0 1 0 80 42", "M80 0V90Q80 128 42 128Q18 128 6 116", ["M18 -50Q40 -28 62 -50", 22]],
  "ö": [84, "M84 42A42 42 0 1 0 0 42A42 42 0 1 0 84 42", ["M18 -46h.01", 30], ["M66 -46h.01", 30]],
  "ü": [76, "M0 0V46Q0 84 38 84Q76 84 76 46V0", "M76 40V84", ["M14 -46h.01", 30], ["M62 -46h.01", 30]],
  "I": [0, "M0 -44V84"],
  "İ": [0, "M0 -20V84", ["M0 -66h.01", 32]],
  "&": [84, "M84 84L18 -6Q4 -44 36 -44Q66 -44 58 -14Q50 6 18 22Q-4 36 2 60Q12 84 40 84Q72 84 82 36"],
};
GLYPHS["’"] = GLYPHS["'"];

const STROKE = 34;
const GAP = 8;
const TOP = -84;
const BOTTOM = 146;
const EM = 150;

const glyph = (letter) => GLYPHS[letter] ?? GLYPHS[letter.toLowerCase()];

function draw(word) {
  let x = STROKE / 2;
  let paths = "";
  for (const letter of word) {
    const [width, ...strokes] = glyph(letter);
    for (const stroke of strokes) {
      const [path, thickness] = Array.isArray(stroke) ? stroke : [stroke, STROKE];
      paths += `<path transform="translate(${x} 0)" d="${path}" stroke-width="${thickness}"/>`;
    }
    x += width + STROKE + GAP;
  }
  const width = x - STROKE / 2 - GAP;
  const size = `width:${(width / EM).toFixed(3)}em;height:${((BOTTOM - TOP) / EM).toFixed(3)}em`;
  const box = `viewBox="0 ${TOP} ${width} ${BOTTOM - TOP}"`;
  return { width: width / EM, html: `<svg class="lettering" aria-hidden="true" style="${size}" ${box}>${paths}</svg>` };
}

function letter(element) {
  const text = element.textContent.trim();
  const words = text.split(/\s+/);
  if (!text) return;
  if (!words.every((word) => [...word].every(glyph))) {
    const width = (word) => [...word].reduce((sum, char) => sum + (/\p{Script=Han}/u.test(char) ? 1.05 : 0.72), 0);
    element.style.setProperty("--widest", Math.max(...words.map(width)).toFixed(2));
    return;
  }
  const drawn = words.map(draw);
  const spoken = document.createElement("span");
  spoken.className = "sr-only";
  spoken.textContent = text;
  element.innerHTML = drawn.map(({ html }) => html).join(" ");
  element.append(spoken);
  element.style.setProperty("--widest", Math.max(...drawn.map(({ width }) => width)).toFixed(2));
  element.classList.add("is-lettered");
}

document.addEventListener("htmx:load", ({ target }) => {
  for (const element of target.querySelectorAll("[data-lettering]:not(.is-lettered)")) letter(element);
});
