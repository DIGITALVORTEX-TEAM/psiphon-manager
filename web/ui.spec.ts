import { test, expect } from "@playwright/test";
import { execFileSync, spawn } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { resolve } from "node:path";
import { DatabaseSync } from "node:sqlite";
test.use({ launchOptions: { channel: "chrome" } });
test("embedded UI and real API", async ({ page }) => {
  const cwd = mkdtempSync(resolve(tmpdir(), "pm-ui-"));
  const bin = resolve(process.platform === "win32" ? "manager.exe" : "manager");
  const password = execFileSync(bin, ["reset"], { cwd, encoding: "utf8" })
    .trim()
    .split(" ")
    .at(-1)!;
  const db = new DatabaseSync(resolve(cwd, "manager.db"));
  db.exec("insert into regions(code,port) values ('NL',20888),('DE',20889)");
  db.close();
  writeFileSync(resolve(cwd, "base.json"), "{}");
  const child = spawn(bin, ["serve"], {
    cwd,
    env: { ...process.env, LISTEN: "127.0.0.1:18543" },
  });
  try {
    const url = "http://127.0.0.1:18543";
    await expect
      .poll(async () =>
        fetch(url)
          .then((r) => r.status)
          .catch(() => 0),
      )
      .toBe(200);
    await page.goto(url);
    await page.getByPlaceholder("Username").fill("admin");
    await page.getByPlaceholder("Password", { exact: true }).fill(password);
    await page.getByRole("button", { name: "Sign in" }).click();
    await expect(page.getByText("Tunnel overview")).toBeVisible();
    await page.getByPlaceholder("Find a country").fill("Neth");
    await expect(page.getByText("Netherlands", { exact: false })).toBeVisible();
    await expect(page.getByText("Germany", { exact: false })).toHaveCount(0);
    await page.getByRole("checkbox", { name: "NL" }).check();
    page.once("dialog", (d) => d.accept("21999"));
    await page.getByTitle("Change port").click();
    await expect(page.getByTitle("Change port")).toHaveText("21999");
    await page.getByTitle("Logs").click();
    await expect(page.getByText(/NL · Latest/)).toBeVisible();
    await page.getByTitle("Theme").click();
    await page.getByText("Settings", { exact: true }).click();
    await page.getByText("Issue read").click();
    await expect(page.locator("pre")).toHaveText(/^[0-9a-f]{48}$/);
    await page.getByText("Revoke all").click();
    await page.getByText("Xray exports", { exact: true }).click();
    await page.getByText("Generate routing").click();
    await expect(page.locator("pre")).toContainText("outbounds");
    await page.getByText("Activity log", { exact: true }).click();
    await expect(page.locator("pre")).toContainText("login");
    await page.setViewportSize({ width: 390, height: 844 });
    await page.getByTitle("Sign out").click();
    await expect(page.getByText("Administrator sign in")).toBeVisible();
  } finally {
    child.kill();
    await new Promise((r) => child.once("close", r));
    rmSync(cwd, { recursive: true, force: true });
  }
});
