import { defineDbFunction } from "../backbone/define";

export const rows = defineDbFunction({ id: "billing.rows", effect: "read", documentation: { summary: "S" } });
