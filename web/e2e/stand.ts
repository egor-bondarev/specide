// Global setup: a bare remote with specs, an editor and a viewer, and a running
// server. Tests get the address and password through process.env; the
// returned function is the teardown.
import { execFileSync, spawn } from "node:child_process";
import { randomBytes } from "node:crypto";
import { existsSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

const gitEnv = {
  ...process.env,
  GIT_CONFIG_GLOBAL: "/dev/null",
  GIT_AUTHOR_NAME: "Colleague",
  GIT_AUTHOR_EMAIL: "colleague@example.com",
  GIT_COMMITTER_NAME: "Colleague",
  GIT_COMMITTER_EMAIL: "colleague@example.com",
};
const git = (cwd: string, ...args: string[]) => execFileSync("git", args, { cwd, env: gitEnv, stdio: "pipe" });

export const users = [
  { login: "anna", name: "Анна Петрова", email: "anna@example.com", role: "editor" },
  { login: "ivan", name: "Иван Читатель", email: "ivan@example.com", role: "viewer" },
];

function makeRemote(dir: string) {
  const work = join(dir, "work");
  git(dir, "init", "--quiet", "--bare", "--initial-branch=main", "remote.git");
  git(dir, "init", "--quiet", "--initial-branch=main", work);
  mkdirSync(join(work, "specs/payments"), { recursive: true });
  writeFileSync(join(work, "README.md"), "# Specs\n\nСпецификации платежей.\n");
  writeFileSync(join(work, "specs/payments/refunds.md"), "# Refunds\n\nВозврат в течение 14 дней.\n");
  git(work, "add", "--all");
  git(work, "commit", "--quiet", "--message", "Add specs");
  git(work, "push", "--quiet", join(dir, "remote.git"), "main");
}

const freePort = () =>
  new Promise<number>((done, fail) => {
    const srv = createServer().listen(0, "127.0.0.1", () => {
      const { port } = srv.address() as { port: number };
      srv.close(() => done(port));
    });
    srv.on("error", fail);
  });

async function waitReady(url: string) {
  for (let i = 0; i < 100; i++) {
    try {
      if ((await fetch(`${url}/api/me`)).status === 401) return;
    } catch {
      // not listening yet
    }
    await new Promise((r) => setTimeout(r, 100));
  }
  throw new Error(`server at ${url} did not start`);
}

export default async function setup() {
  const dir = mkdtempSync(join(tmpdir(), "specide-e2e-"));
  makeRemote(dir);
  const password = randomBytes(12).toString("hex");
  const port = await freePort();
  const image = process.env.E2E_IMAGE;
  let stop: () => void;

  if (image) {
    const runtime = process.env.E2E_RUNTIME ?? "docker";
    const name = `specide-e2e-${port}`;
    // On Linux a bind mount keeps the host owner, and git refuses such a remote without safe.directory.
    execFileSync(runtime, [
      "run", "--detach", "--name", name, "--publish", `127.0.0.1:${port}:8080`,
      "--volume", `${dir}:/stand`, "--env", "SPECIDE_REMOTE_URL=/stand/remote.git",
      "--env", "GIT_CONFIG_COUNT=1", "--env", "GIT_CONFIG_KEY_0=safe.directory", "--env", "GIT_CONFIG_VALUE_0=*",
      image,
    ], { stdio: "pipe" });
    for (const u of users) {
      execFileSync(runtime, ["exec", "--interactive", name, "specide", "user", "add",
        "--login", u.login, "--name", u.name, "--email", u.email, "--role", u.role], { input: password, stdio: ["pipe", "pipe", "pipe"] });
    }
    stop = () => execFileSync(runtime, ["rm", "--force", "--volumes", name], { stdio: "pipe" });
  } else {
    const bin = resolve(import.meta.dirname, "../../bin/specide");
    if (!existsSync(bin)) throw new Error(`no ${bin}: run make build first`);
    const env = { ...process.env, GIT_CONFIG_GLOBAL: "/dev/null", SPECIDE_DATA_DIR: join(dir, "data"), SPECIDE_REMOTE_URL: join(dir, "remote.git"), SPECIDE_LISTEN: `127.0.0.1:${port}` };
    for (const u of users) {
      execFileSync(bin, ["user", "add", "--login", u.login, "--name", u.name, "--email", u.email, "--role", u.role], { env, input: password, stdio: ["pipe", "pipe", "pipe"] });
    }
    const server = spawn(bin, ["serve"], { env, stdio: "ignore" });
    stop = () => server.kill();
  }

  const url = `http://127.0.0.1:${port}`;
  try {
    await waitReady(url);
  } catch (e) {
    stop();
    throw e;
  }
  process.env.E2E_BASE_URL = url;
  process.env.E2E_PASSWORD = password;
  process.env.E2E_REMOTE = join(dir, "remote.git");
  return () => {
    stop();
    rmSync(dir, { recursive: true, force: true });
  };
}
