import { defineEntryPoint } from "../backbone/define";
import { plans } from "./plans";

export const api = defineEntryPoint({ id: "billing.api", target: plans, documentation: { summary: "S" } });
