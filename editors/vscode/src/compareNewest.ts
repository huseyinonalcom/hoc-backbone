/**
 * The version encoded in a candidate path: the deepest path
 * segment shaped like an optional-`v` semver (Volta image dirs,
 * nvm `vX.Y.Z` dirs, FVM version dirs). Null when no segment
 * parses, which sorts below every versioned candidate.
 */
interface VersionSegment {
  key: number[];
  prerelease: boolean;
}

function versionSegmentOf(p: string): VersionSegment | null {
  const segments = p.split(/[\\/]/);
  for (let i = segments.length - 1; i >= 0; i--) {
    const m = /^v?(\d+)\.(\d+)\.(\d+)(?:[-+].*)?$/.exec(segments[i]);
    if (m) {
      return {
        key: [Number(m[1]), Number(m[2]), Number(m[3])],
        prerelease: segments[i].includes("-"),
      };
    }
  }
  return null;
}

/**
 * Newest first: numeric semver comparison, then lexical fallback.
 * Prerelease segments (27.0.0-alpha nightlies managers may hold)
 * rank below every stable, so the newest stable wins.
 */
export function compareNewest(a: string, b: string): number {
  const va = versionSegmentOf(a);
  const vb = versionSegmentOf(b);
  if (va && vb) {
    if (va.prerelease !== vb.prerelease) {
      return va.prerelease ? 1 : -1;
    }
    for (let i = 0; i < 3; i++) {
      if (va.key[i] !== vb.key[i]) {
        return vb.key[i] - va.key[i];
      }
    }
  } else if (va || vb) {
    return va ? -1 : 1;
  }
  return b > a ? 1 : b < a ? -1 : 0;
}
