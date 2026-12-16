import { defineFunctionality } from "./define.js";

function restricted(): void {}

export const feature = defineFunctionality({
  id: "feature",
  handler: () => {
    restricted();
  },
});
