import { defineFunctionality } from "../backbone/define";
import { rows } from "./rows";

export const plans = defineFunctionality({
  id: "billing.plans",
  effect: "read",
  feature: "billing",
  inputSchema: {},
  outputSchema: {},
  tools: [rows],
  handler: () => rows(),
  documentation: { summary: "S" },
});
