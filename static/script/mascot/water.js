import { Stage } from "./stage.js";
import { between, clamp, lerp, pick, polygon, svg } from "./shapes.js";

const COLUMNS = 22;
const PANIC_SECONDS = 10;
const WIDE = 1024;
const BASE_FONT = 17;

function* bob(mascot, water) {
  for (;;) {
    mascot.limp = true;
    if (water.secondsLeft < PANIC_SECONDS) {
      mascot.show("shock").hands(20, 54).push({ sway: between(-200, 200) });
      mascot.grip = "open";
      yield 0.4;
      continue;
    }
    mascot.show(pick(["happy", "ooh", "smug", "think", "happy"])).hands(24, 14);
    mascot.pose({ lookX: between(-1, 0.3), lookY: between(-0.8, 0.3) });
    yield between(0.8, 1.8);
    if (Math.random() > 0.35) continue;
    mascot.grip = "open";
    for (let i = 0; i < 4; i++) {
      mascot.left(i % 2 ? 34 : 16, 44);
      yield 0.15;
    }
    mascot.grip = "";
  }
}

export class Water {
  constructor(root) {
    this.root = root;
    const { start, duration } = root.dataset;
    this.ends = Number(start) + Number(duration);
    this.duration = Number(duration);
    this.stage = new Stage(root, { width: 1, height: 1, settledAfter: 0.5 });
    this.behind = svg("g", {}, root);
    this.far = svg("path", { class: "water-far" }, root);
    this.near = svg("path", { class: "water-near" }, root);
    this.heights = new Array(COLUMNS + 1).fill(0);
    this.speeds = new Array(COLUMNS + 1).fill(0);
    this.fit();
    this.level = this.wanted;
    if (root.dataset.mascot) {
      this.floater = this.stage.add(root.dataset.mascot, { shadow: false });
      this.behind.append(this.floater.root);
      this.floater.play(bob(this.floater, this));
    }
    this.place();
    if (this.floater) this.floater.homeY = this.afloat;
    this.stage.each = (seconds) => this.step(seconds);
    const drawStage = this.stage.draw.bind(this.stage);
    this.stage.draw = () => {
      drawStage();
      this.draw();
    };
    this.stage.open();
    const whenResized = new ResizeObserver(() => {
      if (!root.isConnected) return;
      this.fit();
      this.redrawWhenCalm();
    });
    whenResized.observe(document.querySelector(".stage"));
    whenResized.observe(root);
    this.tick = setInterval(() => this.redrawWhenCalm(), 1000);
  }

  get isWide() {
    return this.width >= WIDE;
  }

  get isCloseUp() {
    return "closeUp" in this.root.dataset;
  }

  get secondsLeft() {
    return Math.max(0, (this.ends - serverNow()) / 1000);
  }

  get wanted() {
    return lerp(this.height, this.full, clamp((this.secondsLeft * 1000) / this.duration));
  }

  fit() {
    this.width = this.root.clientWidth || innerWidth;
    this.height = this.root.clientHeight || innerHeight;
    this.root.setAttribute("viewBox", `0 0 ${this.width} ${this.height}`);
    const board = document.querySelector(".stage").getBoundingClientRect();
    const top = this.root.getBoundingClientRect().top;
    this.zoom = parseFloat(getComputedStyle(document.documentElement).fontSize) / BASE_FONT;
    const roomToFloat = (this.isWide || this.isCloseUp ? 175 : 40) * this.zoom;
    this.full = Math.min(this.height * 0.9, board.bottom - top + roomToFloat);
    this.place();
  }

  place() {
    if (!this.floater) return;
    const isBig = this.isWide || this.isCloseUp;
    const board = document.querySelector(".stage").getBoundingClientRect();
    this.floater.scale = (isBig ? 0.95 : 0.42) * this.zoom;
    this.floater.homeX = isBig ? board.left + board.width / 2 : this.width - 40 * this.zoom;
  }

  surfaceAt(x) {
    const share = clamp(x / this.width) * COLUMNS;
    const column = Math.min(COLUMNS - 1, Math.floor(share));
    return this.level + lerp(this.heights[column], this.heights[column + 1], share - column);
  }

  get afloat() {
    return this.surfaceAt(this.floater.homeX) + 34 * this.floater.scale;
  }

  splash(x, speed) {
    const middle = Math.round(clamp(x / this.width) * COLUMNS);
    for (let away = -2; away <= 2; away++) {
      if (this.speeds[middle + away] !== undefined) this.speeds[middle + away] += speed * (1 - Math.abs(away) * 0.3);
    }
  }

  step(seconds) {
    this.level += (this.wanted - this.level) * Math.min(1, seconds * 3);
    const steps = Math.max(1, Math.ceil(seconds * 90));
    for (let i = 0; i < steps; i++) this.ripple(seconds / steps);
    const rough = this.secondsLeft < PANIC_SECONDS;
    if (Math.random() < seconds * (rough ? 9 : 1.5)) this.splash(between(0, this.width), between(-34, 34) * (rough ? 2.4 : 1));
    if (this.floater) this.carry(seconds);
  }

  ripple(seconds) {
    const { heights, speeds } = this;
    for (let i = 0; i <= COLUMNS; i++) {
      const sides = (heights[i - 1] ?? heights[i]) + (heights[i + 1] ?? heights[i]) - 2 * heights[i];
      speeds[i] += (sides * 260 - heights[i] * 26 - speeds[i] * 1.3) * seconds;
    }
    for (let i = 0; i <= COLUMNS; i++) heights[i] += speeds[i] * seconds;
  }

  carry(seconds) {
    const { floater } = this;
    floater.homeY += (this.afloat - floater.homeY) * Math.min(1, seconds * 9);
    const slope = this.surfaceAt(floater.homeX + 16) - this.surfaceAt(floater.homeX - 16);
    floater.pose({ lean: clamp(slope * 0.9, -24, 24) });
  }

  draw() {
    const wave = (lift, sway) => {
      const points = this.heights.map((height, i) => [
        (i / COLUMNS) * this.width,
        this.level + lift + height * sway + Math.sin(this.stage.time * 1.5 + i * 0.55 + lift) * 3,
      ]);
      return polygon([[0, this.height + 20], ...points, [this.width, this.height + 20]]);
    };
    this.near.setAttribute("d", wave(0, 1));
    this.far.setAttribute("d", wave(-7, -0.6));
  }

  redrawWhenCalm() {
    if (!this.root.isConnected) {
      clearInterval(this.tick);
      this.stage.close();
    } else if (document.documentElement.classList.contains("is-calm")) {
      this.level = this.wanted;
      if (this.floater) this.floater.homeY = this.afloat;
      this.stage.draw();
    }
  }
}
