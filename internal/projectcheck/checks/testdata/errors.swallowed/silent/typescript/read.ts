export function settings(text: string): unknown {
  try {
    return JSON.parse(text);
  } catch (e) {
    console.warn("settings", e);
    return null;
  }
}

export function apply(text: string): void {
  try {
    use(JSON.parse(text));
  } catch {
    // Half written: the next one will do.
  }
}

export function isJSON(text: string): boolean {
  try {
    JSON.parse(text);
    return true;
  } catch {
    return false;
  }
}
