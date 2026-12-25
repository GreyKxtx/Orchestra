import type { Level, Status } from "./api";

const words: Record<Level, string> = {
  fine: "fine",
  warn: "look at it",
  alarm: "alarm",
  silent: "says nothing",
};

export function describe(status: Status): string {
  if (status.level === "silent") {
    return `last heard at ${new Date(status.at).toLocaleTimeString()}`;
  }
  return `${status.temperature.toFixed(1)} °C, ${Math.round(status.humidity)} %`;
}

export function renderSensors(
  list: HTMLUListElement,
  sensors: Status[],
  chosen: string,
  onChoose: (name: string) => void,
): void {
  const items = sensors
    .sort((a, b) => a.sensor.localeCompare(b.sensor))
    .map((status) => {
      const button = document.createElement("button");
      button.type = "button";
      button.className = `sensor ${status.level}`;
      button.setAttribute("aria-pressed", String(status.sensor === chosen));
      button.addEventListener("click", () => onChoose(status.sensor));

      const name = document.createElement("strong");
      name.textContent = status.sensor;
      const values = document.createElement("span");
      values.textContent = describe(status);
      const level = document.createElement("em");
      level.textContent = words[status.level];
      button.append(name, values, level);

      const item = document.createElement("li");
      item.append(button);
      return item;
    });
  list.replaceChildren(...items);
}
