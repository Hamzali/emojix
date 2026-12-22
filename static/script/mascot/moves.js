import { between, pick } from "./shapes.js";

const either = () => pick([-1, 1]);

export const MOVES = {
  *hop(m, height = 42, distance = 0, flips = 0) {
    m.pose({ crouch: 0.8, height: 0.84 }).hands(17, -36);
    yield 0.15;
    m.pose({ crouch: 0, height: 1, lookY: -0.3 }).jump(height, distance, flips).hands(26, 26);
    yield "landed";
    m.hands(12, -28);
    yield 0.3;
  },
  *flip(m) {
    m.show("grit").pose({ lookY: -1 });
    yield* MOVES.hop(m, 10);
    m.show("happy");
    yield* MOVES.hop(m, 112, 0, either());
    m.show("happy").hands(34, 34).pose({ puff: 1 });
    m.grip = "open";
    yield 0.8;
  },
  *wave(m) {
    m.show("happy").pose({ lean: -7 });
    m.grip = "open";
    for (let i = 0; i < 5; i++) {
      m.right(i % 2 ? 34 : 12, 44);
      yield 0.15;
    }
    m.right(12, -26);
    yield 0.25;
  },
  *giggle(m) {
    m.show("happy", "joy").right(-34, -2).left(-8, -20).pose({ blush: 0.8, lean: 6 });
    for (let i = 0; i < 9; i++) {
      m.push({ height: i % 2 ? 1.3 : -1.6, sway: i % 2 ? 50 : -50 });
      yield 0.1;
    }
    yield 0.2;
  },
  *bellyLaugh(m) {
    m.show("laugh", "joy").hands(-22, -18);
    for (let i = 0; i < 8; i++) {
      const down = i % 2;
      m.pose({ open: down ? 0.5 : 1.05, height: down ? 0.9 : 1.09, crouch: down ? 0.4 : 0, bend: down ? -20 : -6 });
      yield 0.14;
    }
    m.show("happy").right(-22, 20).pose({ bend: 8, height: 1, crouch: 0 });
    yield 0.5;
  },
  *slap(m) {
    m.show("laugh", "joy").pose({ bend: 18, crouch: 0.45 });
    for (let i = 0; i < 5; i++) {
      m.right(i % 2 ? 8 : -6, i % 2 ? 0 : -52).push({ height: i % 2 ? 1.5 : -2 });
      yield 0.16;
    }
    m.pose({ bend: 0, crouch: 0 });
    yield 0.3;
  },
  *rollOnFloor(m) {
    m.show("laugh", "joy").hands(-16, -14).pose({ bend: 16 });
    yield 0.3;
    const side = either();
    m.pose({ lean: side * 92, crouch: 0.7, bend: 0 });
    m.kicks = 17;
    yield 0.5;
    for (let i = 0; i < 9; i++) {
      m.push({ height: i % 2 ? 2 : -2 }).pose({ open: i % 2 ? 0.5 : 1.1, lean: side * (88 + (i % 2) * 10) });
      yield 0.13;
    }
    m.kicks = 0;
    m.show("happy").pose({ lean: 0, crouch: 0.4 });
    yield 0.6;
  },
  *gasp(m) {
    m.show("shock").push({ height: 5 }).hands(20, 30).jump(20);
    m.grip = "open";
    m.wander = 0;
    yield "landed";
    m.hands(-26, 10);
    yield 1.1;
  },
  *sniff(m) {
    m.show("sad").pose({ crouch: 0.3, bend: 7 });
    yield 0.4;
    m.push({ height: 2.5 }).pose({ lookY: -0.6 });
    yield 0.25;
    m.push({ height: 2.5 }).right(-32, 18);
    yield 0.4;
    m.stage?.tears(m, 1);
    m.right(-20, 20);
    yield 0.6;
  },
  *cry(m) {
    m.show("wail", "tight").hands(16, -30);
    for (let i = 0; i < 9; i++) {
      m.pose({ open: i % 2 ? 0.65 : 1, bend: i % 2 ? -6 : 6 });
      m.stage?.tears(m, 2);
      yield 0.13;
    }
    m.show("sad").right(-34, 14);
    yield 0.5;
  },
  *sigh(m) {
    m.pose({ height: 1.13, puff: 1.2, lookY: -0.7 });
    yield 0.6;
    m.show("tired").hands(6, -44).pose({ height: 0.84, puff: -0.4, crouch: 0.35, lookY: 0.8, bend: 8 });
    yield 1.1;
  },
  *flop(m) {
    m.show("sad").right(-30, 34).pose({ bend: -14, lookY: -1 });
    yield 0.55;
    const side = either();
    m.eyesAs = "shut";
    m.limp = true;
    m.pose({ lean: side * 92, crouch: 0.9, bend: 0 }).hands(20, 16);
    yield 0.4;
    m.push({ width: 4, height: -3 });
    yield 1.1;
    m.eyesAs = "";
    m.pose({ lid: 0.4, lookX: -side });
    yield 0.5;
    m.limp = false;
    m.pose({ lean: 0, crouch: 0.2 });
    yield 0.7;
  },
  *stomp(m) {
    m.show("angry").hands(12, -22).pose({ crouch: 0.1, puff: 0.6 });
    for (let i = 0; i < 4; i++) {
      m.pose({ lean: i % 2 ? 9 : -9 }).push({ height: -3.5 });
      yield 0.2;
    }
    m.hands(-18, -6);
    yield 0.5;
  },
  *shiver(m) {
    m.show("grit").hands(-22, -4).pose({ crouch: 0.25, eyes: 0.86 });
    for (let i = 0; i < 16; i++) {
      m.push({ sway: i % 2 ? 170 : -170 });
      yield 0.05;
    }
  },
  *shrug(m) {
    m.show("think").hands(30, 8).pose({ height: 0.9, bend: 9, lid: 0.4, lookY: -0.6 });
    m.grip = "open";
    yield 0.9;
  },
  *smug(m) {
    m.show("smug").hands(-22, -14).pose({ bend: -9, lookX: -1 });
    yield 0.7;
    m.pose({ brow: -16, eyes: 1.08 });
    yield 0.22;
    m.pose({ brow: 0, eyes: 1, lookX: 1 });
    yield 0.8;
  },
  *facepalm(m) {
    m.show("tired", "shut").right(-46, 30).push({ height: -3, sway: -120 }).pose({ bend: 10, crouch: 0.25 });
    yield 1.1;
    m.pose({ bend: -5 });
    yield 0.3;
  },
  *think(m) {
    m.show("think").right(-40, -16).left(-20, -26).pose({ lean: 5, lookX: 0.7, lookY: -1 });
    m.taps = 16;
    yield 0.8;
    m.pose({ lookX: -0.7, lean: -4, skew: 0.5 });
    yield 0.8;
  },
  *idea(m) {
    m.show("ooh").push({ height: 5 }).right(8, 56).jump(26);
    m.grip = "point";
    yield "landed";
    m.show("yell");
    yield 0.6;
  },
  *lookAround(m) {
    m.wander = 0;
    for (const side of [-1, 1, pick([-0.4, 0.5])]) {
      m.push({ lid: 12 }).pose({ lookX: side, turn: side * 0.35, lookY: between(-0.5, 0.4), bend: side * 5 });
      yield between(0.4, 0.75);
    }
  },
  *scratch(m) {
    m.pose({ lean: -9, lookX: 0.8, lookY: -0.7, skew: 0.4 }).right(-6, 54);
    yield 0.25;
    for (let i = 0; i < 7; i++) {
      m.right(i % 2 ? -12 : -3, i % 2 ? 48 : 57);
      yield 0.08;
    }
    yield 0.3;
  },
  *stretch(m) {
    m.eyesAs = "tight";
    m.hands(8, 60).pose({ height: 1.32, crouch: -0.2, bend: -7, open: 0.9, mouth: 0.2, curve: 0.3 });
    yield 0.8;
    m.pose({ bend: 8 });
    yield 0.4;
    m.eyesAs = "";
    m.pose({ height: 0.86, open: 0 }).hands(12, -30);
    yield 0.35;
  },
  *doze(m) {
    m.wander = 0;
    m.show("tired").pose({ bend: 5 });
    yield 0.7;
    m.eyesAs = "shut";
    m.pose({ lean: 9, bend: 12, height: 0.94 }).hands(6, -44);
    for (let i = 0; i < 3; i++) {
      m.pose({ puff: i % 2 ? 0 : 1, open: i % 2 ? 0.02 : 0.16 });
      yield 0.6;
    }
    m.pose({ lean: 24 });
    yield 0.28;
    m.show("shock").push({ height: 5 }).pose({ lean: -6, bend: 0 }).hands(26, 14);
    yield 0.5;
  },
  *sneeze(m) {
    m.show("think", "shut");
    for (let i = 0; i < 3; i++) {
      m.pose({ open: 0.25 + i * 0.22, mouth: 0.2, height: 1.06 + i * 0.05, bend: -5 - i * 5 }).hands(14, -8 + i * 8);
      yield 0.32;
    }
    m.eyesAs = "tight";
    m.pose({ open: 0.6, mouth: 0.5, height: 0.76, bend: 32, crouch: 0.5 });
    m.stage?.drops(m, "#fff", 8);
    yield 0.35;
    m.rest().right(-32, 18);
    yield 0.5;
  },
  *hiccup(m) {
    for (let i = 0; i < 3; i++) {
      m.push({ height: 7, sway: between(-90, 90) }).pose({ open: 0.35, mouth: 0, eyes: 1.25 }).jump(9);
      yield 0.16;
      m.pose({ open: 0, eyes: 1 });
      yield between(0.45, 0.8);
    }
  },
  *twist(m) {
    m.show("happy", "joy");
    for (let i = 0; i < 8; i++) {
      const side = i % 2 ? 1 : -1;
      m.pose({ bend: side * 17, lean: side * -7, crouch: 0.3 + 0.25 * (i % 2), turn: side * 0.4 });
      m.left(side > 0 ? 4 : 26, side > 0 ? 22 : -22).right(side > 0 ? 26 : 4, side > 0 ? -22 : 22);
      yield 0.19;
    }
  },
  *disco(m) {
    m.show("happy").left(-14, -24);
    m.grip = "point";
    for (let i = 0; i < 6; i++) {
      const down = i % 2;
      m.right(down ? -30 : 32, down ? -26 : 52).push({ height: down ? -2 : 2 });
      m.pose({ lean: down ? -8 : 8, crouch: down ? 0.45 : 0, lookX: down ? -1 : 1 });
      yield 0.23;
    }
  },
  *cheer(m) {
    m.show("yell");
    m.grip = "open";
    for (let i = 0; i < 3; i++) {
      m.pose({ crouch: 0.6, height: 0.88 }).hands(20, -10);
      yield 0.11;
      m.pose({ crouch: 0, height: 1 }).jump(between(26, 56)).hands(16, 56);
      m.eyesAs = i % 2 ? "joy" : "";
      yield "landed";
    }
    yield 0.15;
  },
  *clap(m) {
    m.show("happy");
    for (let i = 0; i < 8; i++) {
      m.hands(i % 2 ? -46 : -20, i % 2 ? 0 : 4).push({ height: i % 2 ? -1.2 : 1 });
      yield 0.1;
    }
  },
  *hearts(m) {
    m.show("happy", "heart").hands(-28, 4).pose({ blush: 1, open: 0.4, mouth: 0.6 });
    for (let i = 0; i < 6; i++) {
      m.pose({ lean: i % 2 ? 7 : -7, height: i % 2 ? 1.06 : 0.96 });
      m.stage?.heart(m);
      yield 0.24;
    }
  },
  *bow(m) {
    m.hands(26, 10).pose({ puff: 0.8 });
    yield 0.3;
    m.eyesAs = "shut";
    m.left(-34, -14).right(34, 2).pose({ bend: 34, crouch: 0.25, height: 0.92 });
    yield 0.75;
    m.show("happy");
    yield 0.4;
  },
  *tap(m) {
    m.show("smug").hands(-18, -14).pose({ lookX: 1, lookY: -0.3 });
    m.taps = 20;
    yield 1.3;
    m.taps = 0;
    m.pose({ lookX: -1 });
    yield 0.4;
  },
  *wobble(m) {
    m.push({ sway: 420, swayTop: -360, height: -3 }).pose({ lookY: 0.8 });
    yield 0.9;
    m.show("smug").push({ sway: -300, swayTop: 360 });
    yield 0.9;
  },
  *melt(m) {
    m.show("tired").pose({ lookY: 0.5 });
    yield 0.3;
    m.restHeight = 0.42;
    m.pose({ height: 0.42, width: 1.18, crouch: 1, open: 0, curve: 0 }).hands(26, -20);
    yield 1.1;
    m.pose({ lookX: -1 });
    yield 0.4;
    m.pose({ lookX: 1 });
    yield 0.5;
    m.restHeight = 1;
    m.show("smug").pose({ height: 1, width: 1, crouch: 0 }).push({ height: 9 });
    yield 1;
  },
  *squirt(m) {
    m.show("grit", "tight").hands(-14, -10).pose({ height: 0.7, width: 1.1 });
    yield 0.35;
    m.eyesAs = "";
    m.pose({ height: 1.15, width: 1, open: 0.4, mouth: 0 });
    for (let i = 0; i < 4; i++) {
      m.stage?.drops(m, "#ffe45c", 4);
      yield 0.06;
    }
    m.show("ooh");
    yield 0.5;
    m.show("smug");
    yield 0.5;
  },
  *stare(m) {
    m.wander = 0;
    m.hands(-6, -20).pose({ lookX: 0, lookY: 0, eyes: 1.32, lid: 0 });
    yield 0.5;
    for (let i = 0; i < 3; i++) {
      m.pose({ eyes: i % 2 ? 1.16 : 1.42, lean: i % 2 ? -5 : 5 });
      yield 0.34;
    }
    m.push({ lid: 20 }).pose({ eyes: 1, lean: 0 });
    yield 0.4;
  },
  *petals(m) {
    m.show("sad");
    m.wander = 0;
    for (let left = 5; left >= 0; left--) {
      m.right(-10, 56);
      yield 0.16;
      m.petals = left;
      m.stage?.petal(m);
      m.show(left % 2 ? "happy" : "sad").right(26, 24).pose({ lookY: -0.6 }).push({ height: -2 });
      yield 0.3;
    }
    m.show("shock");
    yield 0.6;
    for (let grown = 1; grown <= 6; grown++) {
      m.petals = grown;
      m.push({ height: 2.5, width: 2 });
      yield 0.07;
    }
    m.show("happy");
    yield 0.5;
  },
  *boing(m) {
    m.show("ooh").pose({ height: 0.5, crouch: 0.6 });
    yield 0.32;
    m.show("yell").pose({ height: 1.75, crouch: 0 }).hands(30, 40).jump(70);
    yield "landed";
    m.pose({ height: 1 });
    for (let i = 0; i < 3; i++) {
      m.push({ height: i % 2 ? 9 : -9 }).show(i % 2 ? "happy" : "yell");
      yield 0.3;
    }
    yield 0.5;
  },
  *bridge(m) {
    m.show("grit").pose({ height: 1.5, crouch: -0.2 }).hands(8, 58);
    yield 0.55;
    m.show("smug");
    for (let i = 0; i < 4; i++) {
      m.pose({ bend: i % 2 ? 15 : -15 });
      yield 0.22;
    }
    m.show("shock").pose({ height: 0.7, bend: 0, crouch: 0.6 });
    yield 0.14;
    m.stage?.shake(m);
    yield 0.6;
  },
  *seeds(m) {
    m.show("grit").pose({ puff: 1.2, bend: -14, open: 0, mouth: 0.1 }).hands(-6, -20);
    yield 0.45;
    m.pose({ bend: 18, open: 0.4, mouth: 0.02, curve: 0, puff: 0 });
    for (let i = 0; i < 9; i++) {
      m.stage?.seed(m);
      m.push({ sway: -60 });
      yield 0.06;
    }
    m.show("happy", "joy").pose({ bend: 0 });
    yield 0.5;
  },
  *bristle(m) {
    m.show("grit", "tight").pose({ eyes: 0.9, height: 0.8 }).hands(-10, -14);
    yield 0.4;
    m.show("yell").pose({ eyes: 1.4, height: 1.1 }).hands(40, 30);
    m.grip = "open";
    for (let i = 0; i < 10; i++) {
      m.push({ sway: i % 2 ? 300 : -300 });
      yield 0.06;
    }
    yield 0.3;
  },
  *ignite(m) {
    m.show("angry").hands(-14, -8);
    for (let i = 0; i < 14; i++) {
      m.heat = i / 13;
      m.push({ sway: (i % 2 ? 15 : -15) * i });
      yield 0.07;
    }
    m.show("yell").pose({ brow: 22 }).hands(24, 40);
    for (let i = 0; i < 7; i++) {
      m.stage?.flame(m);
      yield 0.07;
    }
    m.show("sad");
    for (let i = 8; i >= 0; i--) {
      m.heat = i / 8;
      yield 0.05;
    }
  },
  *popUp(m) {
    m.eyesAs = "shut";
    m.pose({ height: 0.75, crouch: 0.9 }).hands(4, -44);
    yield 0.5;
    m.show("yell").jump(96).hands(16, 58);
    m.grip = "open";
    yield "landed";
    m.show("happy").pose({ blush: 1 });
    yield 0.5;
  },
  *fluff(m) {
    m.show("grit", "tight");
    for (let i = 0; i < 14; i++) {
      m.fluffed = i / 13;
      m.push({ sway: i % 2 ? 700 : -700, swayTop: i % 2 ? -500 : 500 });
      yield 0.05;
    }
    m.show("shock");
    yield 0.7;
    m.show("happy");
    for (let i = 7; i >= 0; i--) {
      m.fluffed = i / 8;
      m.right(i % 2 ? -16 : 4, 54);
      yield 0.09;
    }
  },
  *fold(m) {
    m.eyesAs = "shut";
    m.pose({ bend: 62, height: 0.86, lean: 4 }).hands(4, -44);
    yield 1.3;
    m.show("shock").pose({ bend: -26, height: 1.14 }).push({ swayTop: -400 });
    yield 0.35;
    m.show("tired").pose({ bend: 0, height: 1 });
    yield 0.6;
  },
  *guess(m, stageX) {
    m.lookAt(stageX, -0.7).right(10, 50).pose({ open: 0.6, mouth: 0.4 }).push({ height: 3.5 });
    m.grip = "point";
    yield 0.22;
    m.pose({ open: 0.1 });
    yield 0.1;
    m.pose({ open: 0.7 });
    yield 0.2;
    m.pose({ open: 0 });
    yield 0.2;
  },
  *arrive(m) {
    m.show("happy").right(16, 50);
    m.grip = "open";
    yield "arrived";
    yield* MOVES[pick(["wave", "hop", "bow", m.look.trick])](m);
  },
};

export const LAUGHS = ["giggle", "bellyLaugh", "slap", "rollOnFloor"];
export const CHEERS = ["cheer", "flip", "twist", "disco", "clap"];
export const LETDOWNS = ["facepalm", "sigh", "shrug", "stomp", "sniff"];
