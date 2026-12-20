/** Renders a checker type as a bare tracked signature name. */
export function typeNameOf(checker: any, t: any): string | undefined {
  try {
    const viaString = checker.typeToString?.(t);
    if (typeof viaString === "string" && viaString) {
      const lt = viaString.indexOf("<");
      const name = (lt >= 0 ? viaString.slice(0, lt) : viaString).trim();
      // Reject anonymous/structural renderings.
      if (/^[A-Za-z_$][A-Za-z0-9_$]*$/.test(name)) return name;
    }
    const sym = typeof t.getSymbol === "function" ? t.getSymbol() : t.symbol;
    if (sym?.name) return sym.name;
    const alias = typeof t.getAliasSymbol === "function" ? t.getAliasSymbol() : t.aliasSymbol;
    if (alias?.name) return alias.name;
    const target = typeof t.getTarget === "function" ? t.getTarget() : t.target;
    const tsym = typeof target?.getSymbol === "function" ? target.getSymbol() : target?.symbol;
    return tsym?.name ?? undefined;
  } catch {
    return undefined;
  }
}
