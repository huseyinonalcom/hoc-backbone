#!/usr/bin/env node
import { describe } from "./describe.js";

const args = process.argv.slice(2);
if (args.length === 1 && args[0] === "--describe") {
  process.stdout.write(JSON.stringify(describe()) + "\n");
  process.exit(0);
}
if (args.length === 1 && (args[0] === "harvest" || args[0] === "parse")) {
  process.stderr.write(
    `backbone-adapter-ts: TODO(§6.5): ${args[0]} is not implemented (tsgo parser, binder, and checker)\n`,
  );
  process.exit(1);
}
process.stderr.write("usage: backbone-adapter-ts --describe | harvest | parse\n");
process.exit(2);
