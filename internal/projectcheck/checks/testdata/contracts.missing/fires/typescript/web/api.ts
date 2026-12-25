export async function user(id: string) {
  return fetch(`/api/users/${id}`);
}

export async function orders() {
  return fetch("/api/ordres");
}
