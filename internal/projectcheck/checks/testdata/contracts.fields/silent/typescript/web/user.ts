export interface User {
  id: string;
  name: string;
  email: string;
  age?: number;
  note?: string;
  draft?: boolean;
}
