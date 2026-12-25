export type Level = "fine" | "warn" | "alarm" | "silent";

export interface Reading {
  sensor: string;
  at: string;
  temperature: number;
  humidity: number;
}

export interface Status extends Reading {
  level: Level;
}

async function get<T>(path: string): Promise<T> {
  const response = await fetch(path);
  if (!response.ok) {
    throw new Error(`${path}: ${response.status} ${await response.text()}`);
  }
  return response.json() as Promise<T>;
}

export const fetchSensors = () => get<Status[]>("/api/sensors");

export const fetchReadings = (sensor: string, period = "24h") =>
  get<Reading[]>(`/api/sensors/${encodeURIComponent(sensor)}?period=${period}`);

/** Calls back for every new reading; the browser connects again by itself. */
export function watch(onReading: (status: Status) => void, onState: (connected: boolean) => void): () => void {
  const source = new EventSource("/api/live");
  source.onopen = () => onState(true);
  source.onerror = () => onState(false);
  source.onmessage = (event) => onReading(JSON.parse(event.data) as Status);
  return () => source.close();
}
