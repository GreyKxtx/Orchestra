export function settings(text: string): unknown {
  try {
    return JSON.parse(text);
  } catch {
    return null;
  }
}

export function apply(text: string): void {
  try {
    use(JSON.parse(text));
  } catch (e) {}
}
