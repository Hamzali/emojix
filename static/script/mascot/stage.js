import { Mascot, someHabit } from "./figure.js";
import { MOVES } from "./moves.js";
import { between, pick, round, svg } from "./shapes.js";

const LONGEST_FRAME = 0.05;
const MOST_BITS = 60;
const CROWD = 5;
const CROWD_FRAME_MS = 1000 / 30 - 4;

const moving = new Set();
const isCalm = () => document.documentElement.classList.contains("is-calm");

const whileSeen = new IntersectionObserver((entries) => {
  for (const { target, isIntersecting } of entries) {
    if (isIntersecting) moving.add(target.stage);
    else moving.delete(target.stage);
  }
  run();
});

let running = false;
let last = 0;
function run() {
  if (running || moving.size === 0 || isCalm()) return;
  running = true;
  last = performance.now();
  requestAnimationFrame(frame);
}

const isCrowded = () => [...moving].reduce((count, stage) => count + stage.cast.length, 0) > CROWD;

function frame(now) {
  if (isCrowded() && now - last < CROWD_FRAME_MS) return requestAnimationFrame(frame);
  const seconds = Math.min(LONGEST_FRAME, (now - last) / 1000);
  last = now;
  for (const stage of moving) {
    if (stage.root.isConnected) stage.frame(seconds);
    else stage.close();
  }
  running = moving.size > 0 && !isCalm();
  if (running) requestAnimationFrame(frame);
}

document.addEventListener("calmchange", () => {
  for (const stage of moving) stage.settle();
  run();
});

export class Stage {
  constructor(root, { width, height, settledAfter = 2 }) {
    this.root = root;
    root.stage = this;
    root.setAttribute("viewBox", `0 0 ${width} ${height}`);
    root.replaceChildren();
    this.width = width;
    this.height = height;
    this.settledAfter = settledAfter;
    this.cast = [];
    this.bits = [];
    this.time = 0;
    this.story = null;
    this.pause = 0;
  }

  open() {
    this.settle();
    whileSeen.observe(this.root);
    return this;
  }

  close() {
    whileSeen.unobserve(this.root);
    moving.delete(this);
  }

  settle() {
    if (isCalm()) for (let time = 0; time < this.settledAfter; time += 1 / 60) this.advance(1 / 60);
    this.draw();
    this.each?.(0);
  }

  add(name, options) {
    const mascot = new Mascot(this.root, name, options);
    mascot.stage = this;
    this.cast.push(mascot);
    return mascot;
  }

  drop(mascot) {
    mascot.remove();
    this.cast = this.cast.filter((other) => other !== mascot);
  }

  tell(story) {
    this.story = story;
    this.pause = 0;
    return this;
  }

  act(mascot, move, delay = 0, ...details) {
    mascot.play(
      (function* () {
        yield delay;
        yield* MOVES[move](mascot, ...details);
      })(),
    );
  }

  fidget(restingFrom = 1.2, restingTo = 3.4) {
    for (const mascot of this.cast) {
      if (mascot.busy || mascot.goal !== null) continue;
      mascot.restless ??= this.time + between(0.2, restingTo);
      if (this.time < mascot.restless) continue;
      mascot.restless = null;
      this.act(mascot, someHabit(mascot));
      mascot.restless = this.time + 1 + between(restingFrom, restingTo) / mascot.look.tempo;
    }
  }

  advance(seconds) {
    this.time += seconds;
    this.pause -= seconds;
    while (this.story && this.pause <= 0) {
      const { done, value } = this.story.next();
      if (done) this.story = null;
      else this.pause += value;
    }
    for (const mascot of this.cast) mascot.step(seconds);
    this.each?.(seconds);
    for (const bit of this.bits) {
      bit.age += seconds;
      bit.speedY += bit.weight * seconds;
      bit.x += bit.speedX * seconds;
      bit.y += bit.speedY * seconds;
      if (bit.age >= bit.life) bit.element.remove();
    }
    this.bits = this.bits.filter((bit) => bit.age < bit.life);
  }

  draw() {
    for (const mascot of this.cast) mascot.draw();
    for (const { element, x, y, age, life, size, turn } of this.bits) {
      const share = age / life;
      const shown = size * Math.min(1, share * 7) * (share > 0.65 ? 1 - (share - 0.65) / 0.35 : 1);
      element.setAttribute(
        "transform",
        `translate(${round(x)} ${round(y)}) rotate(${round(turn * age)}) scale(${shown.toFixed(2)})`,
      );
    }
  }

  frame(seconds) {
    this.advance(seconds);
    this.draw();
  }

  toss(name, attributes, { x, y, speedX, speedY, weight = 700, life = 0.8, size = 1, turn = 0 }) {
    if (this.bits.length >= MOST_BITS) return;
    const element = svg(name, attributes, this.root);
    this.bits.push({ element, x, y, speedX, speedY, weight, life, size, turn, age: 0 });
  }

  from(mascot, name, attributes, { x = 0, height = 60, speedX = 0, speedY = 0, weight = 700, life, turn }) {
    const { scale } = mascot;
    this.toss(name, attributes, {
      x: mascot.homeX + (mascot.x + x) * scale,
      y: mascot.homeY - (mascot.hover + height) * scale,
      speedX: speedX * scale,
      speedY: speedY * scale,
      weight: weight * scale,
      life,
      turn,
      size: scale,
    });
  }

  tears(mascot, count) {
    for (let i = 0; i < count; i++) {
      const flight = { height: 80, x: between(-20, 20), speedX: pick([-1, 1]) * between(50, 150), speedY: -between(80, 200) };
      this.from(mascot, "path", { d: "M0 -9Q-9 4 0 9Q9 4 0 -9Z", fill: "#35c2ff" }, flight);
    }
  }

  drops(mascot, color, count) {
    for (let i = 0; i < count; i++) {
      const flight = { height: 44, speedX: (i % 2 ? 1 : -1) * between(70, 180), speedY: -between(120, 340) };
      this.from(mascot, "path", { d: "M0 -9Q-9 4 0 9Q9 4 0 -9Z", fill: color }, flight);
    }
  }

  heart(mascot) {
    const heart = { d: "M0 13C-20 -1 -13 -15 -5 -12Q-1 -11 0 -6Q1 -11 5 -12C13 -15 20 -1 0 13Z", fill: "#ff3d14" };
    this.from(mascot, "path", heart, { height: 100, speedX: between(-50, 50), speedY: -between(70, 130), weight: -20, life: 1.2 });
  }

  petal(mascot) {
    const flight = { height: 100, speedX: between(60, 140), speedY: -60, weight: 260, life: 1.3 };
    this.from(mascot, "circle", { r: 22, fill: mascot.look.color }, flight);
  }

  seed(mascot) {
    const flight = { x: 10, height: 42, speedX: between(170, 420), speedY: -between(60, 260), weight: 900, turn: 500 };
    this.from(mascot, "ellipse", { rx: 4.5, ry: 7, fill: "#14110f" }, flight);
  }

  flame(mascot) {
    const flame = { d: "M0 10Q-12 0 -4 -12Q0 -4 2 -14Q14 -2 0 10Z", fill: pick(["#ff8a00", "#ffc800"]) };
    this.from(mascot, "path", flame, { x: between(-34, 34), height: 108, speedY: -130, weight: -40, life: 0.5 });
  }

  shake(mascot) {
    for (const other of this.cast) if (other !== mascot && other.grounded) other.jump(14);
  }

  confetti() {
    const fill = pick(["#ff3d14", "#ffc800", "#fff", "#ff9fd6", "#2436ff", "#00a651"]);
    this.toss(
      "rect",
      { x: -4, y: -7, width: 9, height: 15, rx: 3, fill },
      {
        x: between(0, this.width),
        y: -10,
        speedX: between(-30, 30),
        speedY: between(60, 140),
        weight: 60,
        life: 2.6,
        turn: between(-300, 300),
      },
    );
  }
}
