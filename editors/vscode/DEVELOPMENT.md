# Developing the extension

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
Marketplace from `.github/workflows/release.yml`; see the
repository README.
