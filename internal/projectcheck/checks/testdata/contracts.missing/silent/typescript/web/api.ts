import { API } from "./names";

export async function user(id: string) {
  return fetch(`/api/users/${encodeURIComponent(id)}?full=1`);
}

export async function orders() {
  return fetch(API.orders);
}
