import { defineFn } from "./define";
import { h1 } from "./helpers";
import { b } from "./b";
export const a = defineFn({ id: "a", handler: () => { h1(); b(); } });
