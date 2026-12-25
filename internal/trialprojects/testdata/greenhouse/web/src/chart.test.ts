import { expect, test } from "vitest";

import type { Reading } from "./api";
import { place, toPath } from "./chart";

function readings(...temperatures: number[]): Reading[] {
  return temperatures.map((temperature, i) => ({
    sensor: "north",
    at: new Date(Date.UTC(2025, 4, 1, 12, i)).toISOString(),
    temperature,
    humidity: 60,
  }));
}

test("the warmest is at the top, the oldest at the left", () => {
  expect(place(readings(10, 20, 15), 100, 50)).toEqual([
    { x: 0, y: 50 },
    { x: 50, y: 0 },
    { x: 100, y: 25 },
  ]);
});

test("a flat line lies in the middle", () => {
  expect(place(readings(20, 20), 100, 50).map((p) => p.y)).toEqual([25, 25]);
});

test("nothing gives an empty path", () => {
  expect(toPath(place([], 100, 50))).toBe("");
});
