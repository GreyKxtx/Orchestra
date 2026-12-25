import type { Reading } from "./api";

export interface Point {
  x: number;
  y: number;
}

/** Where the readings lie in a picture of the given size, oldest at the left. */
export function place(readings: Reading[], width: number, height: number): Point[] {
  if (readings.length === 0) {
    return [];
  }
  const times = readings.map((r) => Date.parse(r.at));
  const values = readings.map((r) => r.temperature);
  const from = times[0];
  const span = Math.max(times[times.length - 1] - from, 1);
  const low = Math.min(...values);
  const range = Math.max(...values) - low;
  return readings.map((_, i) => ({
    x: ((times[i] - from) / span) * width,
    y: range === 0 ? height / 2 : height - ((values[i] - low) / range) * height,
  }));
}

export function toPath(points: Point[]): string {
  return points.map((p, i) => `${i === 0 ? "M" : "L"}${p.x.toFixed(1)} ${p.y.toFixed(1)}`).join(" ");
}

export function draw(svg: SVGSVGElement, readings: Reading[]): void {
  const { width, height } = svg.viewBox.baseVal;
  const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
  path.setAttribute("d", toPath(place(readings, width, height)));
  path.setAttribute("class", "line");
  svg.replaceChildren(path);
}
