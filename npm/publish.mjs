import { execFileSync } from "node:child_process";
import { chmodSync, cpSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { join } from "node:path";

const [tag, ...flags] = process.argv.slice(2);
if (!/^v\d+\.\d+\.\d+/.test(tag ?? "")) {
  console.error("usage: node npm/publish.mjs vX.Y.Z [--dry-run]");
  process.exit(1);
}
const version = tag.slice(1);
const dryRun = flags.includes("--dry-run");

const npmOS = { darwin: "darwin", linux: "linux", windows: "win32" };
const npmCPU = { amd64: "x64", arm64: "arm64" };
const outDir = join("dist", "npm");

const readJSON = (path) => JSON.parse(readFileSync(path, "utf8"));
const writeJSON = (path, data) => writeFileSync(path, `${JSON.stringify(data, null, 2)}\n`);

const main = readJSON("npm/fsl/package.json");
main.version = version;
main.optionalDependencies = {};

rmSync(outDir, { recursive: true, force: true });

const binaries = readJSON("dist/artifacts.json").filter((a) => a.type === "Binary");
if (binaries.length === 0) throw new Error("dist/artifacts.json lists no binaries; run goreleaser first");

const packageDirs = binaries.map((artifact) => {
  const os = npmOS[artifact.goos];
  const cpu = npmCPU[artifact.goarch];
  if (!os || !cpu) throw new Error(`no npm platform for ${artifact.goos}/${artifact.goarch}`);

  const name = `@infrasutra/fsl-${os}-${cpu}`;
  const dir = join(outDir, name);
  const target = join(dir, "bin", artifact.name);
  mkdirSync(join(dir, "bin"), { recursive: true });
  cpSync(artifact.path, target);
  chmodSync(target, 0o755);
  writeJSON(join(dir, "package.json"), {
    name,
    version,
    description: `fsl binary for ${os}-${cpu}`,
    license: main.license,
    homepage: main.homepage,
    repository: main.repository,
    os: [os],
    cpu: [cpu],
    files: ["bin"],
  });
  main.optionalDependencies[name] = version;
  return dir;
});

const mainDir = join(outDir, main.name);
cpSync("npm/fsl", mainDir, { recursive: true });
cpSync("README.md", join(mainDir, "README.md"));
writeJSON(join(mainDir, "package.json"), main);

const isPublished = (name) => {
  try {
    return execFileSync("npm", ["view", `${name}@${version}`, "version"], { encoding: "utf8" }).trim() === version;
  } catch {
    return false;
  }
};

for (const dir of [...packageDirs, mainDir]) {
  const { name } = readJSON(join(dir, "package.json"));
  if (!dryRun && isPublished(name)) {
    console.log(`${name}@${version} is already published`);
    continue;
  }
  execFileSync("npm", ["publish", "--access", "public", ...(dryRun ? ["--dry-run"] : [])], {
    cwd: dir,
    stdio: "inherit",
  });
}
