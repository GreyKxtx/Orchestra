interface Base {
  id: string;
  age: number;
}

export interface User extends Base {
  name: string;
  email: string;
}
