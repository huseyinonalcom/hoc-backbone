#!/usr/bin/env node
import { describe } from "./describe.js";
import { harvest } from "./harvest.js";
import { newAPI } from "./newAPI.js";
import { parseFiles } from "./parseFiles.js";
import { signatureAt } from "./signatureAt.js";
import type { HarvestRequest, ParseRequest, SignatureRequest } from "./protocol.js";

async function readStdin(): Promise<string> {
  const chunks: Buffer[] = [];
  for await (const c of process.stdin) {
    chunks.push(c as Buffer);
  }
  return Buffer.concat(chunks).toString("utf8");
}

async function main(): Promise<void> {
  const args = process.argv.slice(2);
  if (args.length === 1 && args[0] === "--describe") {
    process.stdout.write(JSON.stringify(describe()) + "\n");
    process.exit(0);
  }
  if (args.length === 1 && args[0] === "harvest") {
    try {
      const req = JSON.parse(await readStdin()) as HarvestRequest;
      if (req.protocol !== 2 || req.op !== "harvest" || req.language !== "ts") {
        process.stderr.write(`backbone-adapter-ts: unsupported harvest request\n`);
        process.exit(1);
      }
      for (const rec of await harvest(req)) {
        process.stdout.write(JSON.stringify(rec) + "\n");
      }
      process.exit(0);
    } catch (e) {
      process.stderr.write(`backbone-adapter-ts: harvest failed: ${(e as Error)?.message ?? e}\n`);
      process.exit(1);
    }
  }
  if (args.length === 1 && args[0] === "parse") {
    try {
      const req = JSON.parse(await readStdin()) as ParseRequest;
      if (req.protocol !== 2 || req.op !== "parse") {
        process.stderr.write(`backbone-adapter-ts: unsupported parse request\n`);
        process.exit(1);
      }
      // Parse requests carry no repoRoot; files are resolved against cwd
      // (the kernel runs adapters with cwd = repo root).
      const api = await newAPI(process.cwd());
      for (const rec of parseFiles(api, process.cwd(), req.files)) {
        process.stdout.write(JSON.stringify(rec) + "\n");
      }
      process.exit(0);
    } catch (e) {
      process.stderr.write(`backbone-adapter-ts: parse failed: ${(e as Error)?.message ?? e}\n`);
      process.exit(1);
    }
  }
  if (args.length === 1 && args[0] === "signatureAt") {
    try {
      const req = JSON.parse(await readStdin()) as SignatureRequest;
      if (req.protocol !== 2 || req.op !== "signatureAt" || req.language !== "ts") {
        process.stderr.write(`backbone-adapter-ts: unsupported signatureAt request\n`);
        process.exit(1);
      }
      const root = req.repoRoot || process.cwd();
      const api = await newAPI(root);
      const rec = await signatureAt(api, root, req);
      process.stdout.write(JSON.stringify(rec) + "\n");
      process.exit(0);
    } catch (e) {
      process.stderr.write(`backbone-adapter-ts: signatureAt failed: ${(e as Error)?.message ?? e}\n`);
      process.exit(1);
    }
  }
  process.stderr.write("usage: backbone-adapter-ts --describe | harvest | parse | signatureAt\n");
  process.exit(2);
}

void main();
