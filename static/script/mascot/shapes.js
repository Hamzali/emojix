export const INK = "#14110f";
export const TURN = Math.PI * 2;

export const lerp = (from, to, share) => from + (to - from) * share;
export const clamp = (value, low = 0, high = 1) => Math.max(low, Math.min(high, value));
export const between = (low, high) => low + Math.random() * (high - low);
export const pick = (list) => list[Math.floor(Math.random() * list.length)];
export const ease = (share) => (share < 0.5 ? 4 * share ** 3 : 1 - (-2 * share + 2) ** 3 / 2);
export const round = (number) => Math.round(number * 10) / 10;

export function svg(name, attributes = {}, parent) {
  const element = document.createElementNS("http://www.w3.org/2000/svg", name);
  for (const [key, value] of Object.entries(attributes)) element.setAttribute(key, value);
  parent?.append(element);
  return element;
}

export const line = (points) => `M${points.map(([x, y]) => `${round(x)} ${round(y)}`).join("L")}`;
export const polygon = (points) => `${line(points)}Z`;

export function blob(points) {
  const middle = ([ax, ay], [bx, by]) => `${round((ax + bx) / 2)} ${round((ay + by) / 2)}`;
  const start = middle(points.at(-1), points[0]);
  const curves = points.map((point, i) => {
    const next = points[(i + 1) % points.length];
    return `Q${round(point[0])} ${round(point[1])} ${middle(point, next)}`;
  });
  return `M${start}${curves.join("")}Z`;
}

export const ellipse = (x, y, width, height, from = 0, to = TURN, steps = 22) =>
  Array.from({ length: steps + 1 }, (_, i) => {
    const angle = lerp(from, to, i / steps);
    return [x + Math.cos(angle) * width, y + Math.sin(angle) * height];
  });

export const pill = (x, y, width, height) => [
  ...ellipse(x + width - height, y, height, height, -Math.PI / 2, Math.PI / 2, 9),
  ...ellipse(x - width + height, y, height, height, Math.PI / 2, Math.PI * 1.5, 9),
];

export const box = (left, right, bottom, top) => [
  [left, bottom],
  [(left + right) / 2, bottom],
  [right, bottom],
  [right, top],
  [(left + right) / 2, top],
  [left, top],
];

export function trace(path, steps) {
  const probe = svg("path", { d: path });
  const length = probe.getTotalLength();
  return Array.from({ length: steps }, (_, i) => {
    const { x, y } = probe.getPointAtLength((length * i) / steps);
    return [x - 60, 101 - y];
  });
}

export function mix(from, to, share) {
  const channel = (color, i) => parseInt(color.slice(i, i + 2), 16);
  const hex = (i) => Math.round(lerp(channel(from, i), channel(to, i), share)).toString(16).padStart(2, "0");
  return `#${hex(1)}${hex(3)}${hex(5)}`;
}

export class Spring {
  constructor(value, speed, bounce) {
    this.value = this.target = value;
    this.velocity = 0;
    this.speed = speed * TURN;
    this.damping = bounce;
  }

  step(seconds) {
    const pull = this.speed * this.speed * (this.target - this.value);
    this.velocity += (pull - 2 * this.damping * this.speed * this.velocity) * seconds;
    this.value += this.velocity * seconds;
  }

  jumpTo(value) {
    this.value = this.target = value;
    this.velocity = 0;
  }
}
