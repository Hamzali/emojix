import { INK, box, ellipse, pill, trace, clamp, TURN } from "./shapes.js";

const YOLK = "#ffc800";

const TOAST = "M10 101V32Q-6 24 -3 4Q2 -17 28 -17H92Q118 -17 123 4Q126 24 110 32V101Z";
const toast = () => trace(TOAST, 60);

const COAL = [
  [-34, 4],
  [8, -1],
  [44, 8],
  [60, 44],
  [50, 84],
  [22, 116],
  [-16, 113],
  [-50, 92],
  [-61, 46],
];

const melon = (width, height, top) => [...ellipse(0, top, width, height, -Math.PI, 0, 26), [0, top + 1]];

const flower = (figure) =>
  Array.from({ length: 78 }, (_, i) => {
    const angle = (i / 78) * TURN;
    let radius = 38;
    for (let petal = 0; petal < figure.petals; petal++) {
      const away = 37 + clamp(figure.flutter[petal].value, -9, 12);
      const facing = Math.cos(angle - (Math.PI / 2 - (petal * Math.PI) / 3));
      const depth = (away * facing) ** 2 - away * away + 24 * 24;
      if (facing > 0 && depth > 0) radius = Math.max(radius, away * facing + Math.sqrt(depth));
    }
    return [Math.cos(angle) * radius, 59 - Math.sin(angle) * radius];
  });

const spikes = (figure) => {
  const bristle = clamp((figure.at("eyes") - 1.05) * 40 + Math.abs(figure.springs.sway.velocity) * 0.02, -4, 16);
  return Array.from({ length: 22 }, (_, i) => {
    const angle = (i * Math.PI) / 11 - Math.PI / 2;
    const tremble = bristle * (0.6 + 0.4 * Math.sin(i * 2 + figure.time * 14));
    const radius = i % 2 ? 43 : 59 + tremble + clamp(figure.flutter[i % 12].value * 0.4, -5, 6);
    return [Math.cos(angle) * radius, 59 - Math.sin(angle) * radius];
  });
};

const coils = (figure) => {
  const thinner = clamp(figure.at("height"), 0.5, 2) ** -0.8;
  return [pill(0, 14, 54, 13 * thinner), pill(0, 46, 48, 15 * thinner), pill(0, 90, 56, 28 * thinner)];
};

const traced = (path, steps) => {
  let points;
  return () => (points ??= trace(path, steps));
};

export const CAST = {
  jole: {
    color: "#00a651",
    outline: traced(
      "M24 -14Q60 -22 97 -13Q114 -8 113 12Q121 42 114 74Q115 97 94 99Q60 106 25 99Q5 97 6 75Q-1 42 6 12Q4 -9 24 -14Z",
      46,
    ),
    spots: [
      [-36, 92, 7],
      [-24, 103, 4],
      [38, 26, 8],
      [26, 16, 4],
      [-42, 30, 5],
    ],
    spotColor: "#35c97e",
    tempo: 0.85,
    speed: 0.85,
    bounce: 0.13,
    gravity: 1400,
    rest: { lid: 0.5, lookX: -0.7, mouth: 0.08 },
    habits: ["wobble", "melt", "smug", "tap", "shrug", "doze"],
    trick: "melt",
  },
  limon: {
    color: YOLK,
    outline: () => ellipse(0, 59, 59, 59, 0, TURN, 40),
    spots: [
      [-40, 76, 3],
      [-30, 62, 2.5],
      [41, 36, 3],
      [33, 24, 2.5],
      [-34, 22, 3],
    ],
    spotColor: "#e8a800",
    leaf: true,
    tempo: 1.12,
    speed: 1.05,
    bounce: 0.3,
    gravity: 1500,
    rest: { mouth: 0.12 },
    habits: ["giggle", "hop", "wave", "twist", "flip", "lookAround", "squirt"],
    trick: "squirt",
  },
  boncuk: {
    color: "#1f3fe0",
    outline: () => ellipse(0, 59, 59, 59, 0, TURN, 40),
    parts: () => [
      { points: ellipse(0, 124, 7, 7), stroke: YOLK, width: 6 },
      { points: ellipse(-34, 94, 9, 6), fill: "#7d92ff" },
    ],
    eyes: [{ x: 0, y: 0, radius: 37, side: -1 }],
    iris: "#4cc4ff",
    eyeHeight: 69,
    mouthHeight: 17,
    tempo: 0.95,
    speed: 1.2,
    bounce: 0.36,
    gravity: 2100,
    rest: { mouth: 0.02 },
    habits: ["stare", "lookAround", "gasp", "smug"],
    trick: "stare",
  },
  pofuduk: {
    color: "#ff7cc3",
    outline: flower,
    tempo: 0.8,
    speed: 0.72,
    bounce: 0.3,
    gravity: 1050,
    rest: { lid: 0.34, brow: -13, curve: -1, mouth: 0.05 },
    habits: ["sigh", "sniff", "flop", "doze", "scratch", "stretch", "petals"],
    trick: "petals",
  },
  yayli: {
    color: "#00a596",
    outline: coils,
    pieces: true,
    spring: "#006e64",
    eyeHeight: 91,
    mouthHeight: 46,
    shoulder: [47, 46],
    hip: 24,
    tempo: 1.15,
    speed: 0.9,
    bounce: 0.085,
    gravity: 1350,
    rest: { mouth: 0.4 },
    habits: ["boing", "hop", "lookAround", "twist"],
    trick: "boing",
  },
  kopru: {
    color: "#9b6bff",
    outline: traced("M3 101V40A57 57 0 0 1 117 40V101H80V84A20 20 0 0 0 40 84V101Z", 96),
    straight: 3,
    parts: () =>
      [
        [-45, 30],
        [-30, 48],
        [42, 24],
        [34, 46],
        [-47, 62],
        [46, 68],
      ].map(([x, h]) => ({
        points: [
          [x - 6, h],
          [x + 6, h],
        ],
        stroke: "#7f4fe6",
        width: 6,
      })),
    brows: "#5b2fd0",
    eyeHeight: 89,
    mouthHeight: 55,
    hip: 39,
    hipHeight: 2,
    tempo: 0.88,
    speed: 0.9,
    bounce: 0.42,
    gravity: 1900,
    rest: { open: 0.3, mouth: 0.3, eyes: 1.1 },
    habits: ["gasp", "lookAround", "stretch", "stomp", "hiccup", "tap", "bridge"],
    trick: "bridge",
  },
  karpuz: {
    color: "#00a651",
    lids: "#e63547",
    outline: () => [...ellipse(0, 96, 67, 96, -Math.PI, 0, 26), [60, 101], [0, 102], [-60, 101]],
    parts: () => [
      { points: melon(59, 84, 97), fill: "#d9f7b8" },
      { points: melon(53, 76, 98), fill: "#ff4a5c" },
      ...[
        [-38, 62],
        [37, 58],
        [-21, 28],
        [24, 26],
      ].map(([x, h]) => ({ points: ellipse(x, h, 3.5, 5.5, 0, TURN, 8), fill: INK })),
    ],
    eyeHeight: 72,
    mouthHeight: 41,
    shoulder: [58, 74],
    hip: 16,
    tempo: 1,
    speed: 1,
    bounce: 0.28,
    gravity: 1600,
    rest: { mouth: 0.55 },
    habits: ["seeds", "slap", "giggle", "lookAround"],
    trick: "seeds",
  },
  zipzip: {
    color: "#ff8a00",
    outline: spikes,
    straight: 9,
    tempo: 1.45,
    speed: 1.5,
    bounce: 0.3,
    gravity: 1900,
    rest: { mouth: 0.45, eyes: 1.08 },
    habits: ["hop", "flip", "twist", "shiver", "cheer", "bristle"],
    trick: "bristle",
  },
  komur: {
    color: "#3a3550",
    outline: () => COAL,
    straight: 12,
    parts: () => [
      { points: [COAL[7], COAL[6], [-26, 84]], fill: "#57507a", straight: true },
      { points: [COAL[5], COAL[4], [30, 92]], fill: "#4c4569", straight: true },
      { points: [COAL[8], COAL[0], [-40, 38]], fill: "#4c4569", straight: true },
      { points: [[-44, 30], [-30, 36], [-24, 22], [-12, 26]], stroke: "#ff8a00", width: 5, glows: true },
      { points: [[30, 20], [38, 32], [50, 36], [48, 50]], stroke: "#ff8a00", width: 5, glows: true },
    ],
    eyeHeight: 76,
    mouthHeight: 38,
    shoulder: [52, 52],
    hip: 24,
    tempo: 0.9,
    speed: 1.1,
    bounce: 0.5,
    gravity: 2300,
    rest: { lid: 0.28, brow: 17, curve: -1, mouth: 0.2 },
    habits: ["stomp", "tap", "ignite", "sigh", "smug"],
    trick: "ignite",
  },
  tost: {
    color: "#a5501f",
    lids: "#f0b965",
    outline: traced(TOAST, 60),
    straight: 4,
    parts: () => [
      { points: toast().map(([x, h]) => [x * 0.84, 59 + (h - 59) * 0.86]), fill: "#ffcf8a", straight: true },
      { points: [[-38, 20], [-16, 16], [-12, 36], [-34, 40]], fill: "#ffe867", straight: true },
    ],
    eyeHeight: 78,
    mouthHeight: 42,
    shoulder: [52, 52],
    hip: 30,
    tempo: 1.05,
    speed: 1.1,
    bounce: 0.32,
    gravity: 1700,
    rest: { mouth: 0.3, blush: 0.9 },
    habits: ["popUp", "wave", "bow", "hop", "clap"],
    trick: "popUp",
  },
  ponpon: {
    color: "#d81f86",
    outline: () => ellipse(0, 57, 48, 48, 0, TURN, 26),
    fur: "#ff7cc3",
    eyeHeight: 72,
    mouthHeight: 34,
    shoulder: [50, 52],
    hip: 20,
    tempo: 1,
    speed: 0.8,
    bounce: 0.2,
    gravity: 1100,
    rest: { mouth: 0.12, lowLid: 0.12 },
    habits: ["fluff", "sneeze", "scratch", "giggle", "doze"],
    trick: "fluff",
  },
  corap: {
    color: "#ff3d14",
    outline: traced(
      "M16 -17H88V38Q88 46 98 48Q126 52 126 76Q126 101 98 101H42Q10 101 13 68Z",
      60,
    ),
    straight: 4,
    parts: () => [
      { points: box(-46, 30, 104, 121), fill: "#fff", straight: true },
      { points: trace("M96 49Q126 52 126 76Q126 101 100 101Q88 76 96 49Z", 20), fill: YOLK },
      { points: trace("M14 72Q10 101 42 101Q40 78 14 72Z", 16), fill: YOLK },
      { points: box(-46, 30, 30, 38), fill: "#fff", straight: true },
    ],
    eyeHeight: 82,
    mouthHeight: 50,
    faceX: -8,
    shoulder: [25, 52],
    hip: 26,
    tempo: 0.78,
    speed: 0.62,
    bounce: 0.16,
    gravity: 1200,
    rest: { lid: 0.42, mouth: 0.12 },
    habits: ["fold", "doze", "sniff", "shrug", "stretch"],
    trick: "fold",
  },
};
