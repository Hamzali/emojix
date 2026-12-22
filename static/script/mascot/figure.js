import { CAST } from "./cast.js";
import { INK, TURN, Spring, between, blob, clamp, ease, lerp, line, mix, pick, polygon, round, svg } from "./shapes.js";

const STANDING = {
  crouch: 0,
  height: 1,
  width: 1,
  lean: 0,
  bend: 0,
  lookX: 0,
  lookY: 0,
  lid: 0,
  lowLid: 0,
  brow: 0,
  open: 0,
  mouth: 0.1,
  curve: 1,
  skew: 0,
  eyes: 1,
  blush: 0,
  puff: 0,
  turn: 0,
};

export const FACES = {
  happy: { lid: 0, lowLid: 0.25, brow: 0, open: 0, mouth: 0.6, curve: 1, eyes: 1 },
  yell: { lid: 0, lowLid: 0, brow: 0, open: 1.05, mouth: 1, curve: 1, eyes: 1.12 },
  laugh: { lid: 0, brow: 0, open: 0.95, mouth: 0.9, curve: 1 },
  shock: { lid: 0, lowLid: 0, brow: -6, open: 0.75, mouth: 0.12, curve: 0.2, eyes: 1.35 },
  sad: { lid: 0.35, lowLid: 0, brow: -20, open: 0, mouth: 0.3, curve: -1, eyes: 1 },
  wail: { lid: 0.2, brow: -16, open: 0.9, mouth: 0.75, curve: -0.9, eyes: 1 },
  angry: { lid: 0.32, lowLid: 0.15, brow: 22, open: 0, mouth: 0.35, curve: -1, eyes: 1 },
  smug: { lid: 0.5, lowLid: 0.2, brow: 0, open: 0, mouth: 0.5, curve: 1, skew: 0.5, eyes: 1 },
  think: { lid: 0.12, lowLid: 0.1, brow: 0, open: 0, mouth: 0.05, curve: -0.3, skew: -0.5, eyes: 1 },
  tired: { lid: 0.72, lowLid: 0.1, brow: -6, open: 0, mouth: 0.1, curve: -0.4, eyes: 1 },
  ooh: { lid: 0, lowLid: 0, brow: 0, open: 0.45, mouth: 0.02, curve: 0.3, eyes: 1.2 },
  grit: { lid: 0.2, lowLid: 0.35, brow: 14, open: 0.16, mouth: 0.85, curve: 1, eyes: 1 },
};

const EYE_MARKS = {
  joy: { path: (eye) => (eye.iris ? "M-18 6Q0 -18 18 6" : `M${-eye.radius * 0.72} 6Q0 ${-eye.radius} ${eye.radius * 0.72} 6`) },
  shut: { path: ({ radius }) => `M${-radius * 0.72} -2Q0 ${radius * 0.7} ${radius * 0.72} -2` },
  tight: { path: ({ side }) => `M${side * 12} -9L${side * -12} 0L${side * 12} 9` },
  dizzy: { path: () => "M0 0q4 -5 6 1t-8 7t-11 -9t12 -13t16 12t-14 17" },
  heart: { path: () => "M0 13C-20 -1 -13 -15 -5 -12Q-1 -11 0 -6Q1 -11 5 -12C13 -15 20 -1 0 13Z", fill: "#ff3d14" },
};

const LEG = 27;
const TALL = 118;
const STEP_SECONDS = 1 / 85;
const LIMB = { fill: "none", "stroke-linecap": "round", "stroke-linejoin": "round" };
const TWO_EYES = [
  { x: -17, y: 0, radius: 20, side: -1 },
  { x: 18.5, y: 3, radius: 16, side: 1 },
];

let ids = 0;

export class Mascot {
  constructor(parent, name, { x = 0, y = 0, scale = 1, limbs = INK, shadow = true } = {}) {
    this.name = name;
    this.look = CAST[name];
    this.homeX = x;
    this.homeY = y;
    this.scale = scale;
    this.x = this.speedX = this.pushX = 0;
    this.up = this.speedUp = 0;
    this.grounded = true;
    this.flips = this.spin = 0;
    this.goal = null;
    this.pace = 150;
    this.eyesAs = "";
    this.grip = "";
    this.limp = false;
    this.kicks = this.taps = 0;
    this.wander = 1;
    this.petals = 6;
    this.heat = this.fluffed = 0;
    this.restHeight = 1;
    this.time = between(0, 9);
    this.nextBlink = this.time + between(0.5, 3);
    this.nextGlance = this.time;
    this.glance = [0, 0];
    this.wait = 0;
    this.act = this.until = null;
    this.facing = 1;
    this.hip = this.look.hip ?? 22;

    const { speed, bounce } = this.look;
    const spring = (key, ...feel) => [key, new Spring(STANDING[key] ?? 0, ...feel)];
    this.springs = Object.fromEntries([
      spring("crouch", 5, 0.55),
      spring("height", 3.9 * speed, bounce),
      spring("width", 3.9 * speed, bounce),
      spring("lean", 2.4 * speed, 0.42),
      spring("bend", 2.8 * speed, bounce),
      spring("sway", 3.1 * speed, bounce),
      spring("swayTop", 2 * speed, bounce * 0.75),
      spring("lookX", 8, 0.85),
      spring("lookY", 8, 0.85),
      spring("rattleX", 5.5, 0.16),
      spring("rattleY", 5.5, 0.16),
      spring("faceX", 3.2, 0.6),
      spring("faceY", 3.2, 0.6),
      spring("lid", 8, 0.8),
      spring("lowLid", 7, 0.8),
      spring("brow", 5, 0.45),
      spring("open", 6 * Math.max(0.8, speed), 0.42),
      spring("mouth", 5.5, 0.5),
      spring("curve", 6, 0.6),
      spring("skew", 4, 0.6),
      spring("eyes", 5.5, 0.32),
      spring("blush", 2, 1),
      spring("puff", 3.5, 0.35),
      spring("turn", 5, 0.7),
      spring("leaf", 2.6, 0.12),
      spring("tongue", 3.5, 0.25),
      ...["leftX", "leftY", "rightX", "rightY"].map((key) => spring(key, 3.8 * speed + 0.6, 0.4)),
    ]);
    this.flutter = Array.from({ length: 12 }, (_, i) => new Spring(0, (2.2 + (i % 3) * 0.4) * speed, 0.14));
    this.feet = [-1, 1].map((side) => ({ side, x: side * this.hip, up: 0, stride: 0, from: 0 }));
    this.palms = [
      [0, 0],
      [0, 0],
    ];
    this.rest();
    for (const key of Object.keys(this.springs)) this.springs[key].jumpTo(this.springs[key].target);
    this.sketch(parent, limbs, shadow);
  }

  sketch(parent, limbs, shadow) {
    const { look } = this;
    this.root = svg("g", {}, parent);
    this.shadow = shadow && svg("ellipse", { fill: "#0000001c", ry: 6, cy: 1 }, this.root);
    if (look.spring) this.coil = svg("path", { ...LIMB, stroke: look.spring, "stroke-width": 11 }, this.root);
    this.legs = svg("path", { ...LIMB, stroke: limbs, "stroke-width": 8 }, this.root);
    this.shoes = [0, 1].map(() => svg("path", { ...LIMB, stroke: limbs, "stroke-width": 12, d: "M0 -1H8" }, this.root));
    if (look.leaf) {
      const leaf = { d: "M0 6Q-4 -16 20 -24Q30 -4 8 10Z", fill: "#00a651", stroke: "#00a651", "stroke-width": 3 };
      this.leaf = svg("path", { ...leaf, "stroke-linejoin": "round" }, this.root);
    }
    const edge = look.straight && { stroke: look.color, "stroke-width": look.straight, "stroke-linejoin": "round" };
    this.body = svg("path", { fill: look.color, ...edge }, this.root);
    if (look.fur) {
      this.hair = svg("path", { ...LIMB, stroke: look.color, "stroke-width": 10 }, this.root);
      this.strands = svg("path", { ...LIMB, stroke: look.fur, "stroke-width": 5 }, this.root);
    }
    this.parts = (look.parts?.() ?? []).map((part) => ({
      ...part,
      path: svg(
        "path",
        part.stroke ? { ...LIMB, stroke: part.stroke, "stroke-width": part.width } : { fill: part.fill },
        this.root,
      ),
    }));
    this.spots = (look.spots ?? []).map(([x, height, r]) => ({
      x,
      height,
      dot: svg("circle", { r, fill: look.spotColor }, this.root),
    }));
    this.cheeks = [-1, 1].map((side) => ({ side, dot: svg("ellipse", { rx: 9, ry: 6, fill: "#ff5a5f" }, this.root) }));

    const mouthId = `mouth-${ids++}`;
    this.mouthClip = svg("path", {}, svg("clipPath", { id: mouthId }, this.root));
    this.mouth = svg("g", {}, this.root);
    this.maw = svg("path", { fill: INK }, this.mouth);
    const inside = svg("g", { "clip-path": `url(#${mouthId})` }, this.mouth);
    this.tongue = svg("ellipse", { fill: "#ff5f7e" }, inside);
    this.teeth = svg("path", { fill: "#fff" }, inside);
    this.lip = svg("path", { ...LIMB, stroke: INK, "stroke-width": 5.5 }, this.mouth);

    this.face = svg("g", {}, this.root);
    this.eyes = (look.eyes ?? TWO_EYES).map((eye) => {
      const id = `eye-${ids++}`;
      const group = svg("g", {}, this.face);
      svg("circle", { r: eye.radius }, svg("clipPath", { id }, group));
      const ball = svg("g", {}, group);
      svg("circle", { r: eye.radius, fill: "#fff" }, ball);
      const inner = svg("g", { "clip-path": `url(#${id})` }, ball);
      const lids = { fill: look.lids ?? look.color };
      return {
        ...eye,
        group,
        ball,
        iris: look.iris && svg("circle", { r: eye.radius * 0.64, fill: look.iris }, inner),
        pupil: svg("circle", { fill: INK }, inner),
        upper: svg("path", lids, inner),
        lower: svg("path", lids, inner),
        mark: svg("path", { "stroke-linecap": "round", "stroke-linejoin": "round", "stroke-width": 7 }, group),
        shown: "",
      };
    });
    this.brows =
      look.brows &&
      [-1, 1].map((side) => ({
        side,
        path: svg("path", { ...LIMB, d: "M-10 2Q0 -4 10 2", stroke: look.brows, "stroke-width": 8 }, this.root),
      }));
    this.arms = [0, 1].map(() => ({
      sleeve: svg("path", { ...LIMB, stroke: limbs, "stroke-width": 8 }, this.root),
      palm: svg("path", { fill: limbs, stroke: limbs, "stroke-width": 6, "stroke-linecap": "round" }, this.root),
    }));
  }

  at(key) {
    return this.springs[key].value;
  }

  get stageX() {
    return this.homeX + this.x * this.scale;
  }

  get busy() {
    return this.act !== null;
  }

  pose(targets) {
    for (const [key, target] of Object.entries(targets)) this.springs[key].target = target;
    return this;
  }

  push(speeds) {
    for (const [key, speed] of Object.entries(speeds)) this.springs[key].velocity += speed;
    return this;
  }

  show(face, eyesAs = "") {
    this.eyesAs = eyesAs;
    return this.pose(FACES[face]);
  }

  rest() {
    Object.assign(this, { eyesAs: "", grip: "", limp: false, kicks: 0, taps: 0, wander: 1, petals: 6 });
    Object.assign(this, { heat: 0, fluffed: 0, restHeight: 1 });
    return this.pose({ ...STANDING, ...this.look.rest }).hands(9, -34);
  }

  hands(x, y) {
    return this.pose({ leftX: x, leftY: y, rightX: x, rightY: y });
  }

  left(x, y) {
    return this.pose({ leftX: x, leftY: y });
  }

  right(x, y) {
    return this.pose({ rightX: x, rightY: y });
  }

  lookAt(stageX, lookY = 0) {
    return this.pose({ lookX: clamp((stageX - this.stageX) / 90, -1, 1), lookY });
  }

  jump(height, distance = 0, flips = 0) {
    this.speedUp = Math.sqrt(2 * this.look.gravity * height);
    this.airtime = (2 * this.speedUp) / this.look.gravity;
    this.airborne = 0;
    this.speedX = distance / this.airtime;
    this.grounded = false;
    this.flips = flips;
    return this.push({ height: 5 * this.look.speed });
  }

  walkTo(x, pace = 150 * this.look.tempo) {
    this.goal = x;
    this.pace = pace;
    return this;
  }

  play(act) {
    this.act = act;
    this.wait = 0;
    this.until = null;
    return this;
  }

  stop() {
    this.act = this.goal = this.until = null;
    return this.rest();
  }

  perform(seconds) {
    if (!this.act) return;
    this.wait -= seconds * this.look.tempo;
    for (let turns = 0; this.act && turns < 20; turns++) {
      if (this.until === "landed" && !this.grounded) return;
      if (this.until === "arrived" && this.goal !== null) return;
      if (!this.until && this.wait > 0) return;
      const { act } = this;
      const { done, value } = act.next();
      if (this.act !== act) continue;
      if (done) {
        this.act = this.until = null;
        this.rest();
      } else if (typeof value === "number") {
        this.until = null;
        this.wait = value;
      } else {
        this.until = value;
      }
    }
  }

  step(seconds) {
    this.perform(seconds);
    const steps = Math.max(1, Math.ceil(seconds / STEP_SECONDS));
    for (let i = 0; i < steps; i++) this.move(seconds / steps);
    if (this.time > this.nextBlink) {
      this.blinkedAt = this.time;
      this.nextBlink = this.time + (Math.random() < 0.18 ? 0.22 : between(1.6, 5));
    }
    if (this.time > this.nextGlance) {
      this.glance = [between(-1, 1), between(-0.5, 0.5)];
      this.nextGlance = this.time + between(0.6, 2.6);
    }
  }

  move(seconds) {
    const { springs, look } = this;
    const speedBefore = this.speedX;
    this.time += seconds;
    if (this.grounded) this.walk(seconds);
    else this.fly(seconds);

    this.pushX = seconds ? clamp((this.speedX - speedBefore) / seconds, -2600, 2600) : 0;
    springs.sway.target = clamp(-this.pushX * 0.011 - this.speedX * 0.03, -34, 34);
    springs.swayTop.target = springs.sway.value * 1.1 + clamp(-this.pushX * 0.008, -20, 20);
    if (!this.grounded) springs.height.target = 1 + clamp(Math.abs(this.speedUp) * 0.00045, 0, 0.26);
    else if (this.wasFlying) springs.height.target = this.restHeight;
    this.wasFlying = !this.grounded;

    springs.rattleX.velocity -= this.pushX * seconds * 0.011;
    springs.rattleY.velocity += this.grounded ? 0 : clamp(this.speedUp, -500, 500) * seconds * 0.03;
    springs.leaf.target = clamp(-this.speedX * 0.12 + (this.grounded ? 0 : this.speedUp * 0.09), -60, 60);
    springs.leaf.velocity -= this.pushX * seconds * 1.6;
    springs.tongue.target = springs.open.value;
    springs.faceX.target = springs.lookX.target * 7 + springs.turn.target * 22;
    springs.faceY.target = springs.lookY.target * -5;
    for (const key in springs) springs[key].step(seconds);
    for (const spring of this.flutter) {
      const breeze = Math.sin(this.time * 2 + spring.speed) * 3;
      spring.velocity += (breeze - this.pushX * 0.02 * Math.random()) * seconds * 8;
      spring.step(seconds);
    }

    if (this.grounded && Math.abs(this.speedX) > 12) this.facing = Math.sign(this.speedX);
    this.placeFeet(seconds, look);
  }

  walk(seconds) {
    if (this.goal === null) {
      this.speedX *= Math.exp(-seconds * 9);
    } else {
      const left = this.goal - this.x;
      const wanted = clamp(left * 7, -this.pace, this.pace);
      this.speedX += (wanted - this.speedX) * Math.min(1, seconds * 11 * this.look.speed);
      if (Math.abs(left) < 1.5 && Math.abs(this.speedX) < 14) {
        this.goal = null;
        this.speedX = 0;
      }
    }
    this.x += this.speedX * seconds;
  }

  fly(seconds) {
    this.speedUp -= this.look.gravity * seconds;
    this.up += this.speedUp * seconds;
    this.x += this.speedX * seconds;
    this.airborne += seconds;
    if (this.flips) this.spin = this.flips * 360 * ease(clamp(this.airborne / this.airtime));
    if (this.up <= 0 && this.speedUp < 0) this.land(-this.speedUp);
  }

  land(impact) {
    Object.assign(this, { up: 0, speedUp: 0, spin: 0, flips: 0, grounded: true });
    const force = clamp(impact / 520, 0.15, 1.7);
    const { speed } = this.look;
    this.push({
      height: -7.5 * force * speed,
      width: 5 * force * speed,
      crouch: 9 * force,
      leftY: -300 * force,
      rightY: -300 * force,
      rattleY: 26 * force,
      leaf: -600 * force,
      open: 2 * force,
    });
    for (const foot of this.feet) Object.assign(foot, { up: 0, stride: 0 });
    for (const petal of this.flutter) petal.velocity += between(-90, 140) * force;
    if (force > 0.55) this.onLand?.(force);
  }

  placeFeet(seconds) {
    const loose = !this.grounded || this.limp || Math.abs(this.at("lean")) > 42;
    this.feet.forEach((foot, i) => {
      const side = foot.side * this.hip * clamp(this.at("width"), 0.8, 1.3);
      if (loose) {
        const [hipX, hipUp] = this.bodyPoint(side, 4);
        const angle = ((this.at("lean") + this.spin) * Math.PI) / 180;
        const kick = this.kicks ? Math.sin(this.time * this.kicks + i * Math.PI) * 15 : 0;
        const reach = this.flips ? 16 : 24;
        const grip = Math.min(1, seconds * 24);
        const footX = hipX - Math.sin(angle) * reach + foot.side * 4 + Math.cos(angle) * kick;
        const footUp = Math.max(0, hipUp - Math.cos(angle) * reach + Math.abs(kick) * 0.3);
        foot.x = lerp(foot.x, footX, grip);
        foot.up = lerp(foot.up, footUp, grip);
        foot.stride = 0;
        return;
      }
      const ideal = this.x + side + this.speedX * 0.09;
      const pace = Math.abs(this.speedX);
      if (foot.stride > 0) {
        foot.stride += seconds / (0.15 / Math.min(1.7, 0.75 + pace / 320));
        const share = Math.min(1, foot.stride);
        foot.x = lerp(foot.from, ideal + this.speedX * 0.05, ease(share));
        foot.up = Math.sin(share * Math.PI) * (7 + Math.min(14, pace * 0.07));
        if (share === 1) {
          Object.assign(foot, { stride: 0, up: 0 });
          this.push({ height: -0.55 * Math.min(1.4, pace / 130), lean: foot.side * Math.min(60, pace * 0.32) });
        }
        return;
      }
      const tapping = this.taps && i === 1 ? Math.max(0, Math.sin(this.time * this.taps)) * 6 : 0;
      foot.up = lerp(foot.up, tapping, Math.min(1, seconds * 30));
      const other = this.feet[1 - i].stride;
      const mayStep = other === 0 || other >= 0.62;
      if (mayStep && Math.abs(ideal - foot.x) > (pace > 20 ? 9 : 7)) Object.assign(foot, { stride: 0.001, from: foot.x });
    });
  }

  get hover() {
    return LEG * (1 - clamp(this.at("crouch"), -0.25, 1)) + this.up;
  }

  bodyPoint(x, height) {
    const tall = clamp(this.at("height"), 0.4, 1.8);
    const wide = Math.min(1.5, clamp(this.at("width"), 0.5, 1.7) * tall ** -0.7);
    const share = height / TALL;
    const breath = Math.sin(this.time * 2 * this.look.tempo) * 0.014 + this.at("puff") * 0.1;
    const sway = this.at("sway") + this.at("bend") * 0.6;
    const swayTop = this.at("swayTop") + this.at("bend") * 0.4;
    const belly = 1 + (1 - tall) * 0.35 * (1 - share) + breath * Math.sin(clamp(share) * Math.PI);
    const bodyX = x * wide * belly + sway * share + swayTop * share * share;
    const bodyY = height * tall * (1 + breath / 2);

    const lean = (this.at("lean") * Math.PI) / 180;
    const angle = lean + (this.spin * Math.PI) / 180;
    const middle = 59 * tall;
    const fromMiddle = bodyY - middle;
    return [
      this.x + bodyX * Math.cos(angle) + fromMiddle * Math.sin(angle) + Math.sin(lean) * middle,
      this.hover * Math.max(0, Math.cos(lean) * 0.9 + 0.1) +
        middle -
        bodyX * Math.sin(angle) +
        fromMiddle * Math.cos(angle),
    ];
  }

  draw() {
    const { look } = this;
    const on = (x, height) => {
      const [bodyX, bodyUp] = this.bodyPoint(x, height);
      return [bodyX, -bodyUp];
    };
    this.root.setAttribute(
      "transform",
      `translate(${round(this.homeX)} ${round(this.homeY)}) scale(${this.scale.toFixed(3)})`,
    );
    this.drawBody(on, look);
    this.drawFace(on, look);
    this.drawLegs(on);
    this.drawArms(on, look);
    if (this.shadow) {
      this.shadow.setAttribute("cx", round(this.x));
      this.shadow.setAttribute("rx", round(46 * clamp(1 - this.up / 160, 0.25, 1) * clamp(this.at("width"), 0.7, 1.4)));
    }
  }

  drawBody(on, look) {
    const shape = (points, straight) => (straight ? polygon : blob)(points.map(([x, height]) => on(x, height)));
    const outline = look.outline(this);
    this.body.setAttribute(
      "d",
      look.pieces ? outline.map((piece) => shape(piece, true)).join("") : shape(outline, look.straight),
    );
    if (this.coil) this.coil.setAttribute("d", line(Array.from({ length: 9 }, (_, i) => on(i % 2 ? 30 : -30, 8 + i * 11))));
    if (this.hair) this.drawFur(on);
    for (const part of this.parts) {
      const drawn = part.stroke ? line(part.points.map(([x, height]) => on(x, height))) : shape(part.points, part.straight);
      part.path.setAttribute("d", drawn);
      if (part.glows) part.path.style.opacity = this.heat;
    }
    for (const { x, height, dot } of this.spots) {
      const [cx, cy] = on(x, height);
      dot.setAttribute("cx", round(cx));
      dot.setAttribute("cy", round(cy));
    }
    if (this.leaf) {
      const [stemX, stemY] = on(42, 100);
      const [tipX, tipY] = on(48, 112);
      const tilt = (Math.atan2(tipX - stemX, stemY - tipY) * 180) / Math.PI - 22 + clamp(this.at("leaf"), -75, 75);
      this.leaf.setAttribute("transform", `translate(${round(stemX)} ${round(stemY)}) rotate(${round(tilt)})`);
    }
    if (this.heat !== this.drawnHeat) {
      this.drawnHeat = this.heat;
      const color = mix(look.color, "#c7341a", this.heat);
      this.body.setAttribute("fill", color);
      if (look.straight) this.body.setAttribute("stroke", color);
      for (const eye of this.eyes) {
        if (look.lids) break;
        eye.upper.setAttribute("fill", color);
        eye.lower.setAttribute("fill", color);
      }
    }
  }

  drawFur(on) {
    const grown = 1 + this.fluffed * 0.5;
    const drag = clamp(-this.springs.swayTop.velocity * 0.05, -16, 16);
    const drop = clamp(this.springs.height.velocity * 2.2, -12, 12);
    let hair = "";
    for (let i = 0; i < 44; i++) {
      const angle = (i / 44) * TURN + Math.sin(i * 5) * 0.05;
      const length = (15 + Math.sin(i * 7.3) * 5) * grown;
      const wave = Math.sin(this.time * 2.2 + i * 1.7) * 1.8;
      const root = on(Math.cos(angle) * 44, 57 + Math.sin(angle) * 44);
      const middle = on(Math.cos(angle + 0.1) * (48 + length / 2), 57 + Math.sin(angle + 0.1) * (48 + length / 2));
      const tip = on(
        Math.cos(angle) * (48 + length) + drag * (0.6 + 0.4 * Math.sin(i * 3)) + wave,
        57 + Math.sin(angle) * (48 + length) - 5 / grown + drop,
      );
      hair += `M${root.map(round).join(" ")}Q${middle.map(round).join(" ")} ${tip.map(round).join(" ")}`;
    }
    this.hair.setAttribute("d", hair);
    const strands = [
      [-40, 40],
      [-30, 18],
      [34, 22],
      [42, 48],
      [8, 8],
      [-8, 106],
      [14, 108],
      [30, 100],
    ];
    this.strands.setAttribute(
      "d",
      strands.map(([x, height]) => line([on(x, height), on(x * 1.12 + drag * 0.4, height - 10)])).join(""),
    );
  }

  drawFace(on, look) {
    const eyeHeight = look.eyeHeight ?? 81;
    const mouthHeight = look.mouthHeight ?? 39;
    const middle = look.faceX ?? 0;
    const faceX = this.at("faceX");
    const faceY = this.at("faceY");
    const [x, y] = on(middle + faceX, eyeHeight + faceY);
    const [nextX, nextY] = on(middle + faceX + 10, eyeHeight + faceY);
    const tilt = (Math.atan2(nextY - y, nextX - x) * 180) / Math.PI;
    const tall = Math.sqrt(clamp(this.at("height"), 0.5, 1.6));
    const narrow = 1 - Math.abs(this.at("turn")) * 0.12;
    this.face.setAttribute(
      "transform",
      `translate(${round(x)} ${round(y)}) rotate(${round(tilt)}) scale(${(narrow / tall).toFixed(3)} ${tall.toFixed(3)})`,
    );
    for (const eye of this.eyes) this.drawEye(eye);

    const [mouthX, mouthY] = on(middle + faceX * 0.8 + this.at("skew") * 12, mouthHeight + faceY * 0.8);
    this.mouth.setAttribute(
      "transform",
      `translate(${round(mouthX)} ${round(mouthY)}) rotate(${round(tilt - this.at("skew") * 10)})`,
    );
    this.drawMouth();

    for (const { side, dot } of this.cheeks) {
      const [cx, cy] = on(middle + faceX + side * 40, eyeHeight - 26 + faceY);
      dot.setAttribute("cx", round(cx));
      dot.setAttribute("cy", round(cy));
      dot.style.opacity = clamp(this.at("blush")) * 0.75;
    }
    for (const { side, path } of this.brows || []) {
      const lift = 24 + (this.at("eyes") - 1) * 62 + this.at("open") * 8 - this.at("lid") * 16;
      const [browX, browY] = on(faceX + side * 18, eyeHeight + lift);
      const angle = tilt - side * this.at("brow");
      path.setAttribute("transform", `translate(${round(browX)} ${round(browY)}) rotate(${round(angle)})`);
    }
  }

  drawEye(eye) {
    const { radius, side } = eye;
    const size = clamp(this.at("eyes"), 0.4, 1.8);
    eye.group.setAttribute("transform", `translate(${eye.x} ${eye.y}) scale(${size.toFixed(3)})`);
    if (eye.shown !== this.eyesAs) {
      eye.shown = this.eyesAs;
      const mark = EYE_MARKS[this.eyesAs];
      eye.ball.style.display = mark ? "none" : "";
      eye.mark.setAttribute("d", mark?.path(eye) ?? "");
      eye.mark.setAttribute("fill", mark?.fill ?? "none");
      eye.mark.setAttribute("stroke", mark?.fill ? "none" : eye.iris ? "#fff" : INK);
    }
    if (this.eyesAs) {
      const beat = this.eyesAs === "heart" ? 1 + 0.12 * Math.sin(this.time * 9) : 1;
      const spin = this.eyesAs === "dizzy" ? ` rotate(${round((this.time * 400) % 360)})` : "";
      eye.mark.setAttribute("transform", `scale(${((beat * Math.min(27, radius)) / 18).toFixed(3)})${spin}`);
      return;
    }

    const look = (key, glance, rattle) =>
      clamp(this.at(key) + glance * this.wander, -1.1, 1.1) + clamp(this.at(rattle) * 0.5, -0.7, 0.7);
    const lookX = look("lookX", this.glance[0] * 0.3, "rattleX");
    const lookY = look("lookY", this.glance[1] * 0.25, "rattleY");
    const reach = (radius * (eye.iris ? 0.3 : 0.52)) / Math.max(1, Math.hypot(lookX, lookY));
    for (const circle of [eye.iris, eye.pupil]) {
      circle?.setAttribute("cx", round(lookX * reach));
      circle?.setAttribute("cy", round(lookY * reach));
    }
    eye.pupil.setAttribute("r", round(radius * (eye.iris ? 0.34 : size > 1.18 ? 0.36 : 0.5)));

    const sinceBlink = this.time - (this.blinkedAt ?? -1);
    const blink = sinceBlink < 0.17 ? Math.sin((sinceBlink / 0.17) * Math.PI) : 0;
    const lid = clamp(Math.max(this.at("lid"), blink));
    const lowLid = clamp(Math.max(this.at("lowLid"), blink * 0.3));
    const edge = radius + 2;
    const upperEdge = round(-edge + lid * 2 * edge);
    const lowerEdge = round(edge - lowLid * 1.3 * edge);
    eye.upper.setAttribute(
      "d",
      lid > 0.02 ? `M${-edge} ${-edge - 20}H${edge}V${upperEdge}Q0 ${round(upperEdge - 5 + 9 * lid)} ${-edge} ${upperEdge}Z` : "",
    );
    eye.upper.setAttribute("transform", `rotate(${round(-side * this.at("brow"))})`);
    eye.lower.setAttribute(
      "d",
      lowLid > 0.02 ? `M${-edge} ${edge + 20}H${edge}V${lowerEdge + 5}Q0 ${lowerEdge - 7} ${-edge} ${lowerEdge + 5}Z` : "",
    );
  }

  drawMouth() {
    const open = this.at("open");
    const curve = clamp(this.at("curve"), -1.2, 1.3);
    const isOpen = open > 0.06;
    const wide = 7 + clamp(this.at("mouth"), -0.1, 1.2) * 24 * (isOpen ? 1 : 0.62) + (isOpen ? 3 : 0);
    if (!isOpen) {
      for (const path of [this.maw, this.mouthClip, this.teeth]) path.setAttribute("d", "");
      this.tongue.setAttribute("ry", 0);
      const corner = round(-3 * curve);
      this.lip.setAttribute("d", `M${round(-wide)} ${corner}Q0 ${round(8 * curve)} ${round(wide)} ${corner}`);
      return;
    }
    const top = -3 - open * 8;
    const bottom = top + 5 + open * 42;
    const corner = curve >= 0 ? top : lerp(top, bottom, Math.min(0.8, -curve * 0.75));
    const [w, t, b, c] = [wide, top - 3, bottom, corner].map(round);
    const outline = `M${-w} ${c}Q${-w} ${t} 0 ${t}Q${w} ${t} ${w} ${c}Q${w + 3} ${b} 0 ${b}Q${-w - 3} ${b} ${-w} ${c}Z`;
    this.maw.setAttribute("d", outline);
    this.mouthClip.setAttribute("d", outline);
    this.lip.setAttribute("d", "");
    const tongue = clamp(this.at("tongue"), 0, 1.4);
    this.tongue.setAttribute("cx", round(this.at("swayTop") / 4));
    this.tongue.setAttribute("cy", round(bottom + 7 - tongue * 9));
    this.tongue.setAttribute("rx", round(wide * 0.72));
    this.tongue.setAttribute("ry", round(6 + tongue * 7));
    const bite = round(wide * 0.6);
    const grins = open > 0.4 && wide > 20 && curve > 0;
    this.teeth.setAttribute(
      "d",
      grins ? `M${-bite} ${round(top - 6)}H${bite}V${round(top + 4)}Q0 ${round(top + 7)} ${-bite} ${round(top + 4)}Z` : "",
    );
  }

  drawLegs(on) {
    const walking = Math.abs(this.speedX) > 25;
    const dangling = !this.grounded || this.limp;
    let legs = "";
    this.feet.forEach((foot, i) => {
      const [hipX, hipY] = on(foot.side * this.hip, this.name === "kopru" ? 2 : 8);
      const footY = -foot.up - 3;
      const length = Math.hypot(foot.x - hipX, footY - hipY);
      const slack = Math.sqrt(Math.max(0, 33 * 33 - length * length)) * 0.62;
      const toes = walking ? this.facing : foot.side;
      legs += `M${round(hipX)} ${round(hipY)}Q${round((hipX + foot.x) / 2 + slack * toes)} ${round((hipY + footY) / 2)} ${round(foot.x)} ${round(footY)}`;
      const angle = dangling ? this.at("lean") + this.spin : foot.stride ? -18 * toes * Math.sin(foot.stride * Math.PI) : 0;
      this.shoes[i].setAttribute(
        "transform",
        `translate(${round(foot.x)} ${round(footY)}) rotate(${round(angle)}) scale(${toes} 1)`,
      );
    });
    this.legs.setAttribute("d", legs);
  }

  drawArms(on, look) {
    const [shoulderX, shoulderHeight] = look.shoulder ?? [54, 52];
    ["left", "right"].forEach((hand, i) => {
      const side = i ? 1 : -1;
      const [x, y] = on(side * shoulderX + (look.faceX ?? 0), shoulderHeight);
      const palmX = x + side * (this.at(`${hand}X`) + 4) - this.at("sway") * 0.35;
      const reachY = y - this.at(`${hand}Y`);
      const palmY = this.grounded ? Math.min(-4, reachY) : reachY;
      const slack = Math.sqrt(Math.max(0, 54 * 54 - (palmX - x) ** 2 - (palmY - y) ** 2)) / 2;
      const swing = clamp(this.springs[`${hand}Y`].velocity * 0.05, -16, 16);
      const elbowX = (x + palmX) / 2 + side * slack * 0.8;
      const elbowY = (y + palmY) / 2 + slack * 0.45 * (this.at(`${hand}Y`) < 0 ? -0.1 : 1) + swing;
      this.palms[i] = [palmX, palmY];

      const { sleeve, palm } = this.arms[i];
      sleeve.setAttribute(
        "d",
        `M${round(x - side * 4)} ${round(y)}Q${round(elbowX)} ${round(elbowY)} ${round(palmX)} ${round(palmY)}`,
      );
      const fingers = { open: "M3 -3L10 -8M5 0H13M3 3L10 8", point: i === 1 ? "M4 0H17" : "" }[this.grip] ?? "";
      const angle = (Math.atan2(palmY - elbowY, palmX - elbowX) * 180) / Math.PI;
      palm.setAttribute("d", `M-3 0a4 4 0 1 0 8 0a4 4 0 1 0 -8 0Z${fingers}`);
      palm.setAttribute("transform", `translate(${round(palmX)} ${round(palmY)}) rotate(${round(angle)})`);
    });
  }

  remove() {
    this.root.remove();
  }
}

export const someHabit = (mascot) => {
  const choices = mascot.look.habits.filter((habit) => habit !== mascot.lastHabit);
  return (mascot.lastHabit = pick(choices));
};
