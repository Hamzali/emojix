import { Stage } from "./stage.js";
import { Water } from "./water.js";
import { CAST } from "./cast.js";
import { CHEERS, LAUGHS, LETDOWNS } from "./moves.js";
import { between, clamp, pick, svg } from "./shapes.js";

const NAMES = Object.keys(CAST);
const shuffled = (list) => [...list].sort(() => Math.random() - 0.5);
const mascotsIn = (selector) =>
  [...document.querySelectorAll(`${selector} [data-mascot]`)].map((avatar) => ({
    name: avatar.dataset.mascot,
    row: avatar.closest("li"),
  }));

const TO_TELL = ["🍕", "🚀", "🎂", "👻", "🎸", "🐟", "🦁", "🎈", "🌋", "👑", "🚗", "🌵", "🦈", "🐉", "📷", "🍦"];
const HEAD = 150;

function hold(stage) {
  const prop = svg("svg", { width: 104, height: 110, viewBox: "-24 -70 168 178" });
  const art = svg("use", {}, prop);
  const group = svg("g", {}, stage.root);
  group.append(prop);
  let holder = null;
  let lift = 0;
  let speed = 0;
  let size = 0;
  let spin = 0;
  return {
    show(emoji, by) {
      const code = [...emoji].map((part) => part.codePointAt(0).toString(16)).filter((part) => part !== "fe0f");
      art.setAttribute("href", `${stage.root.dataset.sprite}#e${code.join("-")}`);
      holder = by;
      size = 0;
      lift = speed = spin = 0;
      stage.root.append(by.root, group);
    },
    toss() {
      speed = 420;
    },
    away() {
      holder = null;
    },
    step(seconds) {
      size += ((holder ? 1 : 0) - size) * Math.min(1, seconds * 12);
      speed -= 1500 * seconds;
      lift = Math.max(0, lift + speed * seconds);
      spin = lift > 0 ? spin + seconds * 420 : spin * 0.8;
      if (lift === 0) speed = Math.max(0, speed);
      const by = holder ?? this.last;
      if (!by) return;
      this.last = by;
      const [left, right] = by.palms;
      const x = by.homeX + ((left[0] + right[0]) / 2) * by.scale;
      const y = by.homeY + ((left[1] + right[1]) / 2) * by.scale - lift;
      const turn = `rotate(${spin.toFixed(1)}) scale(${(size * by.scale).toFixed(3)}) translate(-52 -104)`;
      group.setAttribute("transform", `translate(${x.toFixed(1)} ${y.toFixed(1)}) ${turn}`);
    },
  };
}

const WAYS_TO_SHOW = {
  *up(mascot) {
    mascot.show("happy").hands(8, 60);
    for (let i = 0; i < 5; i++) {
      mascot.pose({ lean: i % 2 ? 8 : -8, crouch: i % 2 ? 0.35 : 0 });
      yield 0.28;
    }
  },
  *juggle(mascot, prop) {
    mascot.show("grit");
    for (let i = 0; i < 4; i++) {
      mascot.hands(10, 22).pose({ crouch: 0.5 });
      yield 0.16;
      mascot.hands(10, 62).pose({ crouch: 0, lookY: -1 });
      prop.toss();
      yield 0.6;
    }
  },
  *dance(mascot) {
    mascot.show("happy", "joy");
    for (let i = 0; i < 7; i++) {
      const side = i % 2 ? 1 : -1;
      mascot.hands(8, 54 + (i % 2) * 8).pose({ bend: side * 18, lean: side * -8, crouch: 0.2 + 0.3 * (i % 2) });
      yield 0.22;
    }
  },
  *surprise(mascot) {
    mascot.show("yell").jump(34).hands(8, 60);
    yield 1.4;
  },
};

function* charades(stage, prop) {
  let teller;
  let props = [];
  yield 0.6;
  for (;;) {
    teller = pick(stage.cast.filter((mascot) => mascot !== teller));
    const others = stage.cast.filter((mascot) => mascot !== teller);
    if (props.length === 0) props = shuffled(TO_TELL);
    for (const mascot of stage.cast) mascot.stop();
    for (const mascot of others) mascot.lookAt(teller.stageX, -0.6);
    prop.show(props.pop(), teller);
    yield* pick(Object.values(WAYS_TO_SHOW))(teller, prop);
    teller.hands(8, 60);
    others.forEach((mascot, i) => {
      if (Math.random() < 0.5) stage.act(mascot, "guess", i * 0.16, teller.stageX);
      else stage.act(mascot, pick(["think", "scratch", "shrug", "giggle"]), i * 0.1);
    });
    yield 1.6;
    const winner = pick(others);
    winner.stop();
    stage.act(winner, "idea");
    yield 0.8;
    prop.away();
    stage.act(teller, pick(["cheer", "hearts", "flip"]));
    others.forEach((mascot, i) => {
      const happy = mascot === winner || Math.random() < 0.7;
      stage.act(mascot, pick(happy ? [...CHEERS, ...LAUGHS] : LETDOWNS), i * 0.1);
    });
    yield 3.2;
    const until = stage.time + between(1, 2.5);
    while (stage.time < until) {
      stage.fidget(0.4, 1.2);
      yield 0.1;
    }
  }
}

function home(root) {
  const stage = new Stage(root, { width: 640, height: 300, settledAfter: 2.2 });
  shuffled(NAMES)
    .slice(0, 5)
    .forEach((name, i) => stage.add(name, { x: 68 + i * 126, y: 282, scale: 0.94 }));
  const prop = hold(stage);
  stage.each = (seconds) => prop.step(seconds);
  stage.tell(charades(stage, prop)).open();
}

const SEATS_IN_A_ROW = 5;
const shortened = (name) => ([...name].length > 11 ? `${[...name].slice(0, 10).join("")}…` : name);

function lobby(root) {
  const stage = new Stage(root, { width: 600, height: 420, settledAfter: 3 });
  const back = svg("g", {}, root);
  const front = svg("g", {}, root);
  const seated = new Map();

  function seat(index, count) {
    const alone = count <= SEATS_IN_A_ROW;
    const isFront = index < SEATS_IN_A_ROW;
    const inRow = alone ? count : isFront ? SEATS_IN_A_ROW : count - SEATS_IN_A_ROW;
    const gap = Math.min(alone ? 150 : 118, 590 / inRow);
    return {
      x: 300 + ((index % SEATS_IN_A_ROW) - (inRow - 1) / 2) * gap,
      y: alone ? 330 : isFront ? 384 : 178,
      scale: alone ? Math.min(1.15, gap / 118) : isFront ? 0.86 : 0.76,
      row: isFront ? front : back,
    };
  }

  function sync() {
    const here = mascotsIn("#gathered");
    const isFirstLook = seated.size === 0;
    for (const [name, guest] of seated) {
      if (here.some((player) => player.name === name)) continue;
      seated.delete(name);
      guest.label.remove();
      guest.mascot.stop().walkTo(700, 600);
      setTimeout(() => stage.drop(guest.mascot), 1500);
    }
    root.setAttribute("viewBox", here.length <= SEATS_IN_A_ROW ? "0 90 600 280" : "0 0 600 420");
    here.forEach(({ name, row }, i) => {
      const place = seat(i, here.length);
      let guest = seated.get(name);
      if (!guest) {
        const mascot = stage.add(name, place);
        const label = svg("text", { class: "seat-name", "text-anchor": "middle" });
        guest = { mascot, label };
        seated.set(name, guest);
        mascot.x = ((i % 2 ? 660 : -60) - place.x) / place.scale;
        mascot.walkTo(0, isFirstLook ? 700 : 460);
        stage.act(mascot, "arrive");
        for (const other of seated.values()) {
          if (other !== guest && !other.mascot.busy) other.mascot.show("ooh").lookAt(i % 2 ? 660 : -60);
        }
      }
      const { mascot, label } = guest;
      mascot.x += (mascot.homeX - place.x) / place.scale;
      Object.assign(mascot, { homeX: place.x, homeY: place.y, scale: place.scale });
      mascot.walkTo(0, mascot.pace);
      place.row.append(mascot.root, label);
      label.textContent = shortened(row.querySelector("bdi").textContent);
      label.classList.toggle("is-me", row.classList.contains("is-me"));
      label.setAttribute("x", place.x);
      label.setAttribute("y", place.y + 27);
    });
  }

  root.addEventListener("click", ({ clientX, clientY }) => {
    const point = new DOMPoint(clientX, clientY).matrixTransform(root.getScreenCTM().inverse());
    const near = [...seated.values()]
      .map(({ mascot }) => mascot)
      .find((mascot) => Math.abs(point.x - mascot.stageX) < 55 && point.y < mascot.homeY && point.y > mascot.homeY - HEAD);
    if (!near) return;
    near.stop();
    stage.act(near, near.look.trick);
  });
  sync();
  stage.tell(
    (function* () {
      for (;;) {
        stage.fidget(1.5, 5);
        yield 0.1;
      }
    })(),
  );
  stage.open();
  root.sync = () => {
    sync();
    stage.settle();
  };
}

function recap(root) {
  const players = mascotsIn(".recap-players");
  const width = Math.max(420, players.length * 84);
  const stage = new Stage(root, { width, height: 178, settledAfter: 2 });
  const gap = width / players.length;
  players.forEach(({ name, row }, i) => {
    const mascot = stage.add(name, { x: gap * (i + 0.5), y: 166, scale: Math.min(0.86, gap / 118) });
    mascot.x = (i < players.length / 2 ? -width : width) / mascot.scale / 2;
    mascot.walkTo(0, 620);
    const mood = row.dataset.mood;
    const reaction = { solved: CHEERS, told: ["hearts", "bow", "cheer"], missed: LETDOWNS }[mood];
    mascot.show(mood === "missed" ? "sad" : "yell");
    stage.act(mascot, pick(reaction), 0.7 + i * 0.1);
  });
  stage.tell(
    (function* () {
      yield 3.5;
      for (;;) {
        stage.fidget(1, 4);
        yield 0.1;
      }
    })(),
  );
  stage.open();
}

function final(root) {
  const players = mascotsIn(".standings");
  const winners = players.filter(({ row }) => row.classList.contains("is-winner")).slice(0, 3);
  const others = players.filter((player) => !winners.includes(player));
  const stage = new Stage(root, { width: 600, height: 400, settledAfter: 2.4 });
  const size = winners.length === 1 ? 1.75 : 1.15;
  const champions = winners.map(({ name }, i) =>
    stage.add(name, { x: 300 + (i - (winners.length - 1) / 2) * 190, y: others.length ? 336 : 376, scale: size }),
  );
  const crowns = champions.map(() =>
    svg("path", { d: "M-34 0L-40 -44L-18 -24L0 -56L18 -24L40 -44L34 0Z", fill: "#ffc800", stroke: "#ffc800", "stroke-width": 9, "stroke-linejoin": "round" }, root),
  );
  const gap = Math.min(110, 590 / Math.max(1, others.length));
  const crowd = others.map(({ name }, i) =>
    stage.add(name, { x: 300 + (i - (others.length - 1) / 2) * gap, y: 390, scale: Math.min(0.62, gap / 100) }),
  );
  stage.each = () => {
    champions.forEach((champion, i) => {
      const [x, up] = champion.bodyPoint(0, 116);
      const drop = clamp((0.9 - stage.time) * 2.2) * 420;
      const at = [champion.homeX + x * champion.scale, champion.homeY - up * champion.scale - drop];
      const tilt = champion.at("lean") + champion.at("swayTop") * 0.8;
      crowns[i].setAttribute("transform", `translate(${at.map((v) => v.toFixed(1)).join(" ")}) rotate(${tilt.toFixed(1)}) scale(${champion.scale * 0.75})`);
    });
  };
  stage.tell(
    (function* () {
      champions.forEach((champion) => champion.show("ooh").pose({ lookY: -1 }));
      yield 1;
      champions.forEach((champion) => stage.act(champion, pick(["twist", "disco", "clap"])));
      crowd.forEach((mascot, i) => stage.act(mascot, pick(CHEERS), i * 0.09));
      for (let i = 0; i < 40; i++) {
        stage.confetti();
        yield 0.06;
      }
      champions.forEach((champion) => stage.act(champion, champion.look.trick));
      crowd.forEach((mascot, i) => stage.act(mascot, "bow", i * 0.08));
      yield 3;
      for (;;) {
        stage.fidget(0.8, 3);
        yield 0.1;
      }
    })(),
  );
  stage.open();
}

const alone = (name, moves) => (root) => {
  const stage = new Stage(root, { width: 260, height: 220, settledAfter: 1 });
  const mascot = stage.add(name, { x: 130, y: 206, scale: 1.2 });
  stage.tell(
    (function* () {
      for (;;) {
        for (const move of moves) {
          stage.act(mascot, move);
          while (mascot.busy) yield 0.1;
          yield between(0.4, 1.2);
        }
      }
    })(),
  );
  stage.open();
};

const PILE = [4, 3, 2, 1];
const STEP = 62;
const LEAPER = "zipzip";

function full(root) {
  const floor = 372;
  const scale = 0.46;
  const stage = new Stage(root, { width: 300, height: 380, settledAfter: 0.6 });
  const names = shuffled(NAMES.filter((name) => name !== LEAPER));
  PILE.forEach((count, row) => {
    for (let i = 0; i < count; i++) {
      const x = 150 + (i - (count - 1) / 2) * 70;
      stage.add(names.pop(), { x, y: floor - row * STEP, scale, shadow: row === 0 });
    }
  });
  const pile = [...stage.cast];
  const top = floor - PILE.length * STEP;
  const leaper = stage.add(LEAPER, { x: 150, y: top, scale, shadow: false });
  stage.tell(
    (function* () {
      for (;;) {
        leaper.stop();
        Object.assign(leaper, { homeY: top, x: 0, speedX: 0, up: 420, speedUp: 0, grounded: false, kicks: 22 });
        leaper.show("yell").hands(30, 50);
        yield 0.75;
        leaper.kicks = 0;
        leaper.show("happy");
        pile.forEach((mascot, i) => mascot.show(i % 2 ? "shock" : "grit").push({ height: -5, sway: between(-90, 90) }));
        yield 0.5;
        for (let i = 0; i < 4; i++) {
          const side = i % 2 ? 1 : -1;
          leaper.pose({ lean: side * 16 });
          for (const mascot of pile) mascot.pose({ bend: side * 10 });
          yield 0.26;
        }
        leaper.show("shock").hands(30, 50).jump(40, 260, 1);
        Object.assign(leaper, { up: (floor - top) / scale, homeY: floor });
        yield 1;
        leaper.walkTo(700, 500);
        for (const mascot of pile) mascot.rest();
        pile.forEach((mascot, i) => stage.act(mascot, pick(["giggle", "bellyLaugh", "slap"]), i * 0.05));
        yield 3;
      }
    })(),
  );
  stage.open();
}

const SCENES = {
  home,
  lobby,
  recap,
  final,
  full,
  lost: alone("kopru", ["gasp", "lookAround", "scratch", "shrug"]),
  lonely: alone("pofuduk", ["lookAround", "sigh", "sniff", "doze", "cry", "flop", "tap"]),
};

let water;
document.addEventListener("htmx:load", ({ target }) => {
  if (!target.isConnected) return;
  for (const root of target.querySelectorAll("svg[data-scene]")) if (!root.stage) SCENES[root.dataset.scene](root);
  const surface = target.querySelector("svg.water");
  if (surface && !surface.stage) water = new Water(surface);
  if (target.matches(".msg, .hint-list")) water?.splash(between(0, water.width), -30);
  if (target.matches(".gather-list")) document.querySelector("svg[data-scene=lobby]")?.sync?.();
});
