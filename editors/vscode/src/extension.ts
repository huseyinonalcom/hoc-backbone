import * as path from "node:path";
import * as vscode from "vscode";
import {
  LanguageClient,
  LanguageClientOptions,
  ServerOptions,
  TransportKind,
  Trace,
} from "vscode-languageclient/node";
import {
  AdapterBuildResult,
  AdapterLang,
  ADAPTER_LANGS,
  ensureServerTree,
} from "./clientBuild";
import { AdapterTreeItem, ADAPTER_LABELS, AdaptersTreeProvider } from "./adaptersView";
import { findToolchain, ToolchainKind } from "./toolchain";
import { trackFunctionsWithSignature } from "./trackSignature";

/**
 * Activation flow: unless backbone.serverPath overrides the server
 * binary, the kernel and bridge are assembled in global storage and
 * the server starts; each full run reports the languages the config
 * scans (backbone/irStatus), and adapters for those languages are
 * then built on this machine — the VSIX ships only the kernel +
 * bridge binaries and the adapter sources. A newly built adapter
 * triggers backbone/rerun. Toolchain discovery runs settings > PATH >
 * common locations, with a wizard prompt when discovery fails. The
 * Backbone Adapters view (Explorer) plus the Backbone Adapters
 * output channel report per-adapter results with Retry / Locate
 * actions; the status bar reflects the worst state at a glance.
 */

let client: LanguageClient | undefined;
let statusBar: vscode.StatusBarItem | undefined;
let adaptersProvider: AdaptersTreeProvider | undefined;
let adaptersOutput: vscode.OutputChannel | undefined;
let startedServerPath: string | undefined;
let lastIrFresh: boolean | undefined;
let lastConfigError: string | undefined;
let buildingAdapters = false;
/** Languages the server's last full run scanned. */
let serverLanguages: AdapterLang[] = [];
/** Languages whose adapter was already resolved in this session. */
const handledLanguages = new Set<AdapterLang>();
/** Serialises adapter builds within this window. */
let buildQueue: Promise<unknown> = Promise.resolve();

interface IrStatus {
  runId?: string;
  ageMs?: number;
  fresh?: boolean;
  finishedAt?: number;
  /** Set when the last full run stopped on a config (tool) error. */
  error?: string;
  /** Languages of the scanned files (full runs only). */
  languages?: string[];
}

const KIND_FOR_LANG: Record<AdapterLang, ToolchainKind> = {
  go: "go",
  ts: "node",
  dart: "dart",
};

function toolchainNoun(lang: AdapterLang): string {
  return lang === "ts" ? "Node.js" : ADAPTER_LABELS[lang];
}

function refreshStatusBar(): void {
  if (!statusBar) {
    return;
  }
  const failures = adaptersProvider?.failures() ?? [];
  if (buildingAdapters) {
    statusBar.text = "$(sync~spin) Backbone building adapters";
    statusBar.tooltip =
      "Backbone is building adapter payloads on this machine (see the Backbone Adapters view).";
  } else if (lastConfigError) {
    statusBar.text = "$(error) Backbone config error";
    statusBar.tooltip = `Backbone config error: ${lastConfigError} See the diagnostic on the config file and the Backbone output.`;
  } else if (failures.length > 0) {
    const names = failures.map((f) => ADAPTER_LABELS[f.lang]).join(", ");
    statusBar.text = `$(warning) Backbone adapters: ${failures.length} failed`;
    statusBar.tooltip = `Backbone adapters that could not be built: ${names}. Open the Backbone Adapters view (Explorer) to see errors and Retry.`;
  } else if (lastIrFresh === false) {
    statusBar.text = "$(warning) Backbone stale";
    statusBar.tooltip = "Backbone IR is stale.";
  } else if (startedServerPath) {
    statusBar.text = "$(check) Backbone";
    statusBar.tooltip = "Backbone language server is running.";
  } else {
    statusBar.text = "$(sync~spin) Backbone";
    statusBar.tooltip = "Backbone is starting.";
  }
  statusBar.show();
}

function logAdapters(message: string): void {
  adaptersOutput?.appendLine(message);
}

async function focusAdaptersView(): Promise<void> {
  try {
    await vscode.commands.executeCommand("backbone.adapters.focus");
  } catch {
    adaptersOutput?.show(true);
  }
}


/**
 * The repository the server runs on: the first workspace folder with
 * a backbone.config.mts at its root, else the first folder.
 */
async function backboneRoot(): Promise<vscode.WorkspaceFolder | undefined> {
  const folders = vscode.workspace.workspaceFolders ?? [];
  for (const folder of folders) {
    try {
      await vscode.workspace.fs.stat(
        vscode.Uri.joinPath(folder.uri, "backbone.config.mts")
      );
      return folder;
    } catch {
      // no config in this folder
    }
  }
  return folders[0];
}


function resolveToolchain(
  lang: AdapterLang,
  config: vscode.WorkspaceConfiguration
): string | undefined {
  const kind = KIND_FOR_LANG[lang];
  return findToolchain(kind, {
    platform: process.platform,
    env: process.env,
    settingsPath: config.get<string>(`toolchain.${kind}`, ""),
  });
}

async function promptForToolchain(
  lang: AdapterLang,
  config: vscode.WorkspaceConfiguration,
  force: boolean
): Promise<string | undefined> {
  const noun = toolchainNoun(lang);
  const kind = KIND_FOR_LANG[lang];
  if (!force) {
    const choice = await vscode.window.showWarningMessage(
      `Backbone could not find the ${noun} toolchain. Locate the executable to build the ${ADAPTER_LABELS[lang]} adapter on this machine?`,
      "Locate executable…",
      "Not now"
    );
    if (choice !== "Locate executable…") {
      return undefined;
    }
  }
  const uris = await vscode.window.showOpenDialog({
    canSelectFiles: true,
    canSelectFolders: false,
    canSelectMany: false,
    title: `Select the ${noun} executable`,
    filters:
      process.platform === "win32"
        ? { Executables: ["exe", "bat", "cmd"] }
        : { Executables: ["*"] },
  });
  const picked = uris?.[0]?.fsPath;
  if (!picked) {
    return undefined;
  }
  await config.update(
    `toolchain.${kind}`,
    picked,
    vscode.ConfigurationTarget.Global
  );
  logAdapters(`saved ${noun} toolchain to settings: ${picked}`);
  return picked;
}

interface BuildRunOptions {
  /** Languages to build; omitted means none (kernel and bridge only). */
  langs?: AdapterLang[];
  onlyLang?: AdapterLang;
  forceAll?: boolean;
}

interface BuildRunOutcome {
  serverPath?: string;
  /** Whether any adapter payload was (re)built rather than reused. */
  rebuilt: boolean;
}

/**
 * Resolves toolchains (discovery + wizard for missing ones) and runs
 * the on-client build under a progress notification. Returns the
 * assembled kernel path, or undefined when assembly itself failed
 * (already messaged with View/Retry actions).
 */
function runAdapterBuild(
  context: vscode.ExtensionContext,
  opts: BuildRunOptions
): Promise<BuildRunOutcome> {
  const run = buildQueue.then(() => runAdapterBuildNow(context, opts));
  buildQueue = run.catch(() => undefined);
  return run;
}

async function runAdapterBuildNow(
  context: vscode.ExtensionContext,
  opts: BuildRunOptions
): Promise<BuildRunOutcome> {
  const config = vscode.workspace.getConfiguration("backbone");
  const needed: Record<AdapterLang, boolean> = { go: false, ts: false, dart: false };
  for (const lang of opts.langs ?? []) {
    needed[lang] = true;
  }
  if (opts.onlyLang) {
    needed[opts.onlyLang] = true;
  }
  const toolchains: Partial<Record<AdapterLang, string>> = {};
  for (const lang of ADAPTER_LANGS) {
    if (!needed[lang]) {
      continue;
    }
    let tc = resolveToolchain(lang, config);
    if (!tc) {
      tc = await promptForToolchain(lang, config, false);
    }
    if (tc) {
      toolchains[lang] = tc;
    }
  }

  buildingAdapters = true;
  for (const lang of ADAPTER_LANGS) {
    if (needed[lang]) {
      adaptersProvider?.setBuilding(lang, true);
    }
  }
  refreshStatusBar();
  try {
    const version = String(
      (context.extension.packageJSON as { version: string }).version
    );
    const { serverPath, results } = await vscode.window.withProgress(
      {
        location: vscode.ProgressLocation.Notification,
        title: opts.onlyLang
          ? `Backbone: building the ${ADAPTER_LABELS[opts.onlyLang]} adapter…`
          : "Backbone: building adapters on this machine…",
        cancellable: false,
      },
      async () =>
        ensureServerTree({
          extensionPath: context.extensionPath,
          storagePath: context.globalStorageUri.fsPath,
          version,
          platform: process.platform,
          arch: process.arch,
          needed,
          toolchains,
          forceAll: opts.forceAll,
          forceLang: opts.onlyLang,
          log: (m) => logAdapters(m),
          onResult: (r: AdapterBuildResult) => {
            adaptersProvider?.setResult(r);
          },
        })
    );
    adaptersProvider?.setResults(results);
    buildingAdapters = false;
    adaptersProvider?.setBuilding(undefined, false);
    refreshStatusBar();

    // Fresh failures (not remembered ones) get a one-time message with
    // actions; the view + status bar carry the persistent state.
    const freshFailures = results.filter(
      (r) => r.status === "failed" && !r.warning
    );
    if (freshFailures.length > 0) {
      const names = freshFailures
        .map((r) => ADAPTER_LABELS[r.lang])
        .join(", ");
      const choice = await vscode.window.showWarningMessage(
        `Backbone: the ${names} adapter(s) failed to build. The language server started without them; harvests for those languages will report the adapter as unavailable.`,
        "View adapters",
        "Retry build"
      );
      if (choice === "View adapters") {
        await focusAdaptersView();
      } else if (choice === "Retry build") {
        return runAdapterBuildNow(context, { langs: opts.langs, forceAll: true });
      }
    }
    return { serverPath, rebuilt: results.some((r) => r.status === "built") };
  } catch (err) {
    buildingAdapters = false;
    adaptersProvider?.setBuilding(undefined, false);
    refreshStatusBar();
    const message = err instanceof Error ? err.message : String(err);
    logAdapters(`adapter build failed: ${message}`);
    const choice = await vscode.window.showErrorMessage(
      `Backbone adapter build failed: ${message}`,
      "View adapters",
      "Retry"
    );
    if (choice === "View adapters") {
      adaptersOutput?.show(true);
      await focusAdaptersView();
    } else if (choice === "Retry") {
      return runAdapterBuildNow(context, opts);
    }
    return { rebuilt: false };
  }
}

/**
 * Builds the adapters for languages the server scans that this
 * session has not resolved yet, and asks the server to rerun when a
 * payload was newly built.
 */
async function buildReportedLanguages(
  context: vscode.ExtensionContext,
  languages: string[]
): Promise<void> {
  serverLanguages = ADAPTER_LANGS.filter((l) => languages.includes(l));
  const missing = serverLanguages.filter((l) => !handledLanguages.has(l));
  if (missing.length === 0) {
    return;
  }
  for (const lang of missing) {
    handledLanguages.add(lang);
  }
  const { rebuilt } = await runAdapterBuild(context, { langs: serverLanguages });
  if (rebuilt) {
    void client?.sendNotification("backbone/rerun");
  }
}

/**
 * The server environment: the resolved toolchain directories first on
 * PATH, so the bridge and the payloads it spawns find go, node and
 * dart the same way the adapter build did.
 */
function serverEnv(
  config: vscode.WorkspaceConfiguration
): NodeJS.ProcessEnv {
  const env: NodeJS.ProcessEnv = { ...process.env };
  const pathKey =
    Object.keys(env).find((k) => k.toUpperCase() === "PATH") ?? "PATH";
  const dirs: string[] = [];
  for (const lang of ADAPTER_LANGS) {
    const tc = resolveToolchain(lang, config);
    if (tc) {
      const dir = path.dirname(tc);
      if (!dirs.includes(dir)) {
        dirs.push(dir);
      }
    }
  }
  if (dirs.length > 0) {
    env[pathKey] = [...dirs, env[pathKey] ?? ""]
      .filter((p) => p !== "")
      .join(path.delimiter);
  }
  return env;
}

async function startLanguageServer(
  serverBin: string,
  context?: vscode.ExtensionContext
): Promise<void> {
  startedServerPath = serverBin;
  const config = vscode.workspace.getConfiguration("backbone");
  const serverArgs: string[] = [];
  const root = await backboneRoot();
  if (root) {
    serverArgs.push("--root", root.uri.fsPath);
  }
  const serverOptions: ServerOptions = {
    command: serverBin,
    args: serverArgs,
    transport: TransportKind.stdio,
    options: { env: serverEnv(config) },
  };
  const watch = (glob: string) =>
    vscode.workspace.createFileSystemWatcher(
      root ? new vscode.RelativePattern(root, glob) : glob
    );

  const clientOptions: LanguageClientOptions = {
    documentSelector: [
      { scheme: "file", language: "go" },
      { scheme: "file", language: "typescript" },
      { scheme: "file", language: "typescriptreact" },
      { scheme: "file", language: "dart" },
    ],
    // Changes made outside editor buffers (another tool, a checkout)
    // arrive as didChangeWatchedFiles; the server reruns when they
    // touch the config or the scanned sources.
    synchronize: {
      fileEvents: [
        watch("backbone.config.mts"),
        watch("**/*.{go,ts,tsx,mts,cts,dart}"),
      ],
    },
    outputChannelName: "Backbone",
  };

  client = new LanguageClient(
    "backbone",
    "Backbone",
    serverOptions,
    clientOptions
  );

  const traceSetting = config.get<string>("trace.server", "off");
  void client.setTrace(
    traceSetting === "verbose"
      ? Trace.Verbose
      : traceSetting === "messages"
        ? Trace.Messages
        : Trace.Off
  );

  client.onNotification("backbone/irStatus", (status: IrStatus) => {
    lastIrFresh = status.fresh;
    if (status.error) {
      lastConfigError = status.error;
    } else if (status.fresh) {
      lastConfigError = undefined;
    }
    refreshStatusBar();
    if (context && status.languages) {
      void buildReportedLanguages(context, status.languages);
    }
  });

  refreshStatusBar();
  client.start().then(
    () => undefined,
    (err: unknown) => {
      const message = err instanceof Error ? err.message : String(err);
      void vscode.window.showErrorMessage(
        `Backbone language server failed to start (${serverBin}): ${message}`
      );
    }
  );
}

async function buildAndMaybeStart(
  context: vscode.ExtensionContext,
  opts: BuildRunOptions
): Promise<void> {
  const { serverPath, rebuilt } = await runAdapterBuild(context, opts);
  if (serverPath && !startedServerPath) {
    await startLanguageServer(serverPath, context);
  } else if (rebuilt) {
    // The bridge spawns payloads per request, so a rerun picks up the
    // rebuilt adapter.
    void client?.sendNotification("backbone/rerun");
  }
}

export async function activate(
  context: vscode.ExtensionContext
): Promise<void> {
  adaptersOutput = vscode.window.createOutputChannel("Backbone Adapters");
  context.subscriptions.push(adaptersOutput);

  adaptersProvider = new AdaptersTreeProvider();
  context.subscriptions.push(
    vscode.window.registerTreeDataProvider(
      "backbone.adapters",
      adaptersProvider
    )
  );

  statusBar = vscode.window.createStatusBarItem(
    vscode.StatusBarAlignment.Left,
    100
  );
  statusBar.command = "backbone.showAdapters";
  statusBar.text = "$(sync~spin) Backbone";
  statusBar.show();
  context.subscriptions.push(statusBar);

  context.subscriptions.push(
    vscode.commands.registerCommand(
      "backbone.showAdapters",
      async () => {
        await focusAdaptersView();
      }
    ),
    vscode.commands.registerCommand(
      "backbone.retryAdapters",
      async (arg?: unknown) => {
        const lang =
          arg instanceof AdapterTreeItem ? arg.lang : undefined;
        await buildAndMaybeStart(
          context,
          lang
            ? { langs: serverLanguages, onlyLang: lang }
            : { langs: serverLanguages, forceAll: true }
        );
      }
    ),
    vscode.commands.registerCommand(
      "backbone.locateToolchain",
      async (arg?: unknown) => {
        const lang: AdapterLang =
          arg instanceof AdapterTreeItem ? arg.lang : "go";
        const config = vscode.workspace.getConfiguration("backbone");
        const picked = await promptForToolchain(lang, config, true);
        if (picked) {
          await buildAndMaybeStart(context, { langs: serverLanguages, onlyLang: lang });
        }
      }
    ),
    vscode.commands.registerCommand(
      "backbone.trackSignature",
      async () => {
        await trackFunctionsWithSignature(client);
      }
    )
  );

  const config = vscode.workspace.getConfiguration("backbone");
  const override = config.get<string>("serverPath", "").trim();
  if (override !== "") {
    logAdapters(
      `using backbone.serverPath override: ${override} (on-client adapter builds skipped)`
    );
    for (const lang of ADAPTER_LANGS) {
      adaptersProvider.setResult({
        lang,
        status: "not-needed",
        warning:
          "External server via backbone.serverPath; on-client adapter builds are skipped.",
      });
    }
    await startLanguageServer(override);
    return;
  }

  await buildAndMaybeStart(context, {});
}

export function deactivate(): Thenable<void> | undefined {
  if (statusBar) {
    statusBar.dispose();
    statusBar = undefined;
  }
  if (!client) {
    return undefined;
  }
  const stop = client.stop();
  client = undefined;
  startedServerPath = undefined;
  return stop;
}
