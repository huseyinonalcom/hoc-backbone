import { greet, Greeter } from "./a.js";

export function welcome(name: string): string {
  return new Greeter().greet(name) + " from b";
}

export const greeting = greet("b");
