export async function begin(client: Client) {
  await client.request("session.strat", {});
  await client.request("session.close", {});
}
