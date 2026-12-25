export async function begin(client: Client) {
  await client.request("session.start", {});
}
