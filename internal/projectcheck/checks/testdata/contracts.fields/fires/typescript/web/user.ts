export interface User {
  id: string;
  name: string;
  email: string;
  age: number;
}

export const label = (u: User) => `${u.name}, ${u.age}`;
