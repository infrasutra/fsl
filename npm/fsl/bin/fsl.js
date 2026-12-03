#!/usr/bin/env node
const { spawnSync } = require("node:child_process");

const platformPackage = `@infrasutra/fsl-${process.platform}-${process.arch}`;
const executable = process.platform === "win32" ? "fsl.exe" : "fsl";

let binary;
try {
  binary = require.resolve(`${platformPackage}/bin/${executable}`);
} catch {
  console.error(
    `fsl: no prebuilt binary for ${process.platform}-${process.arch}; ${platformPackage} is not installed.\n` +
      "Reinstall without --omit=optional, or use go install github.com/infrasutra/fsl/cmd/fsl@latest",
  );
  process.exit(1);
}

const result = spawnSync(binary, process.argv.slice(2), { stdio: "inherit" });
if (result.error) throw result.error;
process.exit(result.status ?? 1);
