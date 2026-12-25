import { client } from "./client";

export async function find(email: string) {
  return client.query('SELECT "id" FROM "User" WHERE "email" = $1', [email]);
}

// A user of the program, and no table.
export const user = { name: "someone" };
