import * as vscode from "vscode";
import {
  AdapterBuildResult,
  AdapterLang,
  ADAPTER_LANGS,
} from "./clientBuild";

/**
 * Explorer tree listing the three adapter payloads built on this
 * machine: which built, which failed (with the descriptive error in
 * the tooltip), which toolchain is missing, and which were not
 * needed for this workspace. Retry / locate-toolchain actions hang
 * off the items via view/item/context menus in package.json.
 */

export const ADAPTER_LABELS: Record<AdapterLang, string> = {
  go: "Go",
  ts: "TypeScript",
  dart: "Dart",
};

type StatusGroup = "built" | "failed" | "missing" | "skipped" | "building";

function groupOf(
  result: AdapterBuildResult | undefined,
  building: boolean
): StatusGroup {
  if (building) {
    return "building";
  }
  if (!result) {
    return "skipped";
  }
  switch (result.status) {
    case "built":
    case "cached":
      return "built";
    case "failed":
      return "failed";
    case "no-toolchain":
      return "missing";
    case "not-needed":
      return "skipped";
  }
}

function descriptionOf(
  result: AdapterBuildResult | undefined,
  building: boolean
): string {
  if (building) {
    return "building…";
  }
  if (!result) {
    return "not built yet";
  }
  switch (result.status) {
    case "built":
      return result.warning ? "built (with warning)" : "built";
    case "cached":
      return "built (cached)";
    case "failed":
      return "failed — open for details, then Retry";
    case "no-toolchain":
      return "toolchain not found — locate it to build";
    case "not-needed":
      return "not needed in this workspace";
  }
}

function tooltipOf(
  lang: AdapterLang,
  result: AdapterBuildResult | undefined,
  building: boolean
): string {
  const lines: string[] = [`**${ADAPTER_LABELS[lang]} adapter**`];
  lines.push("", `Status: ${descriptionOf(result, building)}`);
  if (result?.toolchain) {
    lines.push("", `Toolchain: \`${result.toolchain}\``);
  }
  if (result?.payloadPath) {
    lines.push("", `Payload: \`${result.payloadPath}\``);
  }
  if (result?.warning) {
    lines.push("", `Warning:\n\n\`\`\`\n${result.warning}\n\`\`\``);
  }
  if (result?.error) {
    lines.push("", `Error:\n\n\`\`\`\n${result.error}\n\`\`\``);
  }
  const group = groupOf(result, building);
  if (group === "failed") {
    lines.push("", "Use Retry (refresh icon) to rebuild this adapter.");
  } else if (group === "missing") {
    lines.push(
      "",
      "Use Locate Toolchain to pick the executable; it is saved to settings."
    );
  }
  return lines.join("\n");
}

export class AdapterTreeItem extends vscode.TreeItem {
  constructor(
    public readonly lang: AdapterLang,
    public readonly result: AdapterBuildResult | undefined,
    building: boolean
  ) {
    super(
      `${ADAPTER_LABELS[lang]} adapter`,
      vscode.TreeItemCollapsibleState.None
    );
    const group = groupOf(result, building);
    this.description = descriptionOf(result, building);
    const md = new vscode.MarkdownString(tooltipOf(lang, result, building));
    md.supportThemeIcons = false;
    this.tooltip = md;
    this.contextValue = `backbone-adapter-${lang}-${group}`;
    switch (group) {
      case "built":
        this.iconPath = new vscode.ThemeIcon(
          "check",
          new vscode.ThemeColor("charts.green")
        );
        break;
      case "failed":
        this.iconPath = new vscode.ThemeIcon(
          "error",
          new vscode.ThemeColor("charts.red")
        );
        break;
      case "missing":
        this.iconPath = new vscode.ThemeIcon(
          "warning",
          new vscode.ThemeColor("charts.yellow")
        );
        break;
      case "building":
        this.iconPath = new vscode.ThemeIcon("sync~spin");
        break;
      case "skipped":
        this.iconPath = new vscode.ThemeIcon("circle-slash");
        break;
    }
  }
}

export class AdaptersTreeProvider
  implements vscode.TreeDataProvider<AdapterTreeItem>
{
  private readonly results = new Map<AdapterLang, AdapterBuildResult>();
  private readonly building = new Set<AdapterLang>();
  private readonly onDidChangeTreeDataEmitter =
    new vscode.EventEmitter<AdapterTreeItem | undefined | void>();
  readonly onDidChangeTreeData = this.onDidChangeTreeDataEmitter.event;

  setResult(result: AdapterBuildResult): void {
    this.results.set(result.lang, result);
    this.building.delete(result.lang);
    this.refresh();
  }

  setResults(results: AdapterBuildResult[]): void {
    for (const r of results) {
      this.results.set(r.lang, r);
      this.building.delete(r.lang);
    }
    this.refresh();
  }

  setBuilding(lang: AdapterLang | undefined, building: boolean): void {
    if (lang === undefined) {
      this.building.clear();
    } else if (building) {
      this.building.add(lang);
    } else {
      this.building.delete(lang);
    }
    this.refresh();
  }

  /** Results that block harvesting for a needed language. */
  failures(): AdapterBuildResult[] {
    return [...this.results.values()].filter(
      (r) => r.status === "failed" || r.status === "no-toolchain"
    );
  }

  getTreeItem(item: AdapterTreeItem): vscode.TreeItem {
    return item;
  }

  getChildren(): AdapterTreeItem[] {
    return ADAPTER_LANGS.map(
      (lang) =>
        new AdapterTreeItem(
          lang,
          this.results.get(lang),
          this.building.has(lang)
        )
    );
  }

  private refresh(): void {
    this.onDidChangeTreeDataEmitter.fire();
  }
}
