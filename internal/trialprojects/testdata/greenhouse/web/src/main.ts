import { fetchReadings, fetchSensors, watch, type Reading, type Status } from "./api";
import { draw } from "./chart";
import { renderSensors } from "./sensors";

const list = document.querySelector<HTMLUListElement>("#sensors")!;
const chart = document.querySelector<SVGSVGElement>("#chart")!;
const title = document.querySelector<HTMLHeadingElement>("#chart-title")!;
const connection = document.querySelector<HTMLParagraphElement>("#connection")!;

const sensors = new Map<string, Status>();
let chosen = "";
let shown: Reading[] = [];

function render() {
  renderSensors(list, [...sensors.values()], chosen, choose);
}

async function choose(name: string) {
  chosen = name;
  render();
  const readings = await fetchReadings(name);
  if (chosen !== name) {
    return; // another one was chosen while this was loading
  }
  shown = readings;
  title.textContent = `${name}, last 24 hours`;
  draw(chart, shown);
}

async function refresh() {
  for (const status of await fetchSensors()) {
    sensors.set(status.sensor, status);
  }
  render();
}

watch(
  (status) => {
    sensors.set(status.sensor, status);
    render();
    if (status.sensor === chosen) {
      shown.push(status);
      draw(chart, shown);
    }
  },
  (connected) => {
    connection.textContent = connected ? "Live" : "No connection, trying again…";
    if (connected) {
      refresh().catch((err: unknown) => console.error("cannot load the sensors", err));
    }
  },
);

// A sensor that falls silent sends nothing, so ask now and then.
setInterval(() => refresh().catch(() => {}), 60_000);
