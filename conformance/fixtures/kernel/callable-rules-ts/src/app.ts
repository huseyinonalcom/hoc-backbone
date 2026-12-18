import { defineFunctionality } from "./define.js";

function restricted(): void {}

export const tracked = defineFunctionality({
  id: "tracked",
  handler: () => {
    restricted();
  },
});

export function plain(): void {
  void Promise.resolve().then(() => {
    restricted();
  });
}
