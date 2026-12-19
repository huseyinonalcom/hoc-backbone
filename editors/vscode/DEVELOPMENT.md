# Developing the extension

To build and install the extension from this checkout, run from the
repository root:

```sh
node scripts/build-vsix.mjs --install code   # or cursor, codium, windsurf
```

It writes `dist/vsix/backbone-<version>-<target>.vsix` for this
machine (pass a target such as `linux-x64` to cross-package) and
installs it. The step-by-step equivalent, from `editors/vscode`:

```sh
npm install
npm run build:server   # stage kernel + bridge + adapter sources for this platform
npm run compile
npm run package        # produce backbone.vsix with @vscode/vsce
code --install-extension backbone.vsix
npm run smoke          # extension-host test in a downloaded VS Code
```

`node scripts/build-server.js --all` stages per-target kernel,
bridge, and sources for every supported platform into `bin/` and
`sources/` for multi-target packaging. Packaging builds only the
kernel and bridge; it does not fail when adapter binaries or
toolchains are missing on the packaging machine.

Releases package one VSIX per target and publish them to the
Marketplace and Open VSX from `.github/workflows/release.yml`; see
the repository README.
