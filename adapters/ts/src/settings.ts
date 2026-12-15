/**
 * TS adapter settings (hand-written). The wire `settings` field is
 * free-form in the generated protocol types (protocol.ts); this
 * adapter's own settings shape lives here.
 */

export interface TrackedTypeSetting {
  signature: string;
  nodeType: string;
}

export interface TsSettings {
  extensions?: string[];
  trackedTypes?: TrackedTypeSetting[];
}
