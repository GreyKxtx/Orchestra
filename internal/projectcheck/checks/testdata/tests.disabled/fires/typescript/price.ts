export const total = (n: number, each: number): number => n * each
export const discount = (sum: number): number => (sum > 1000 ? sum / 10 : 0)
