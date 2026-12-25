type User = { id: string; name: string; email: string; age: number };

export function Card({ user }: { user: User }) {
  return <b title={user.email}>{user.age}</b>;
}
