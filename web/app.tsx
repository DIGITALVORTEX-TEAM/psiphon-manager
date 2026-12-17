import React, { useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import {
  Network,
  Globe2,
  Activity,
  KeyRound,
  FileJson,
  Sun,
  Moon,
  LogOut,
  RotateCw,
  Play,
  Square,
  ScrollText,
  Copy,
  Search,
  Download,
  ArrowDownLeft,
  ArrowUpRight,
  Settings2,
  Radio,
} from "lucide-react";
import "./style.css";

type Region = {
  Code: string;
  Port: number;
  IP: string;
  Country: string;
  MS: number;
  Enabled: boolean;
  Healthy: boolean;
  Started: number;
  Checked: number;
  Up: number;
  Down: number;
};
type Stats = {
  regions: Region[];
  cpu: number;
  ram: number;
  configured: boolean;
  now: number;
  csrf: string;
};
const names = new Intl.DisplayNames(["en"], { type: "region" });
const flag = (c: string) =>
  String.fromCodePoint(...[...c].map((x) => 127397 + x.charCodeAt(0)));
const bytes = (n: number) => {
  let i = Math.min(4, Math.floor(Math.log(Math.max(1, n)) / Math.log(1024)));
  return (
    (n / 1024 ** i).toFixed(i ? 1 : 0) + " " + ["B", "KB", "MB", "GB", "TB"][i]
  );
};
const pages = ["Overview", "Xray exports", "Activity log", "Settings"];
const icons = [Globe2, FileJson, ScrollText, Settings2];
const brand = (
  <strong className="flex items-center gap-3 text-lg">
    <span className="logo">
      <Network size={22} />
    </span>
    Psiphon Manager
  </strong>
);
let csrf = "";
async function api(path: string, body?: object) {
  const r = await fetch(
    "/api/" + path,
    body
      ? {
          method: "POST",
          headers: { "Content-Type": "application/json", "X-CSRF": csrf },
          body: JSON.stringify(body),
        }
      : {},
  );
  if (!r.ok) {
    if (r.status === 401 && path !== "login")
      window.dispatchEvent(new Event("expired"));
    throw Error(await r.text());
  }
  return r.json();
}
function Chart({ data }: { data: number[][] }) {
  const max = Math.max(1, ...data.flat());
  return (
    <svg
      role="img"
      aria-label="Recent transfer rate"
      viewBox="0 0 600 86"
      preserveAspectRatio="none"
      className="w-full h-24 mt-4"
    >
      {[1, 28, 56, 85].map((y) => (
        <path
          key={y}
          stroke="var(--line)"
          strokeDasharray="4 4"
          d={"M0 " + y + "H600"}
        />
      ))}
      {["#42d7bb", "#9189fc"].map((color, j) => (
        <polyline
          key={j}
          stroke={color}
          fill="none"
          strokeWidth="2.4"
          points={data
            .map(
              (v, i) =>
                ((30 - data.length + i) * 600) / 29 +
                "," +
                (83 - (v[j] * 78) / max),
            )
            .join(" ")}
        />
      ))}
    </svg>
  );
}
function App() {
  const [stats, set] = useState<Stats>(),
    [page, show] = useState(0),
    [dark, theme] = useState(localStorage.theme !== "light"),
    [busy, wait] = useState(false),
    [message, notify] = useState(""),
    [selected, select] = useState<string[]>([]),
    [query, search] = useState(""),
    [filter, filterBy] = useState(""),
    [region, logs] = useState(""),
    [events, lines] = useState<string[]>([]),
    [host, address] = useState("127.0.0.1"),
    [prefix, tag] = useState("psiphon-"),
    [output, preview] = useState(""),
    [token, secret] = useState(""),
    [series, plot] = useState<number[][]>([]),
    [refresh, updated] = useState(0);
  useEffect(() => {
    document.documentElement.className = dark ? "" : "light";
    localStorage.theme = dark ? "dark" : "light";
  }, [dark]);
  function clear() {
    set(undefined);
    csrf = "";
    secret("");
    preview("");
    logs("");
    lines([]);
    select([]);
    show(0);
    plot([]);
  }
  async function load() {
    const s: Stats = await api("stats");
    csrf = s.csrf;
    set(s);
  }
  useEffect(() => {
    window.addEventListener("expired", clear);
    load().catch(() => {});
    return () => window.removeEventListener("expired", clear);
  }, []);
  useEffect(() => {
    if (!stats) return;
    let alive = true;
    async function tick() {
      try {
        const s: Stats = await api("stats");
        if (alive && csrf === s.csrf) set(s);
        if (region || page === 2) {
          const a = await api(region ? "logs?code=" + region : "audit");
          if (alive) lines(a);
        }
      } catch {
        if (alive)
          notify("Connection interrupted. Displayed data may be stale.");
      }
    }
    tick();
    const id = setInterval(tick, 3000);
    return () => {
      alive = false;
      clearInterval(id);
    };
  }, [!!stats, region, page, refresh]);
  const rows = stats?.regions || [],
    active = rows.filter((r) => r.Healthy),
    enabled = rows.filter((r) => r.Enabled);
  const total = (k: "Up" | "Down") => rows.reduce((n, r) => n + r[k], 0);
  const prev = React.useRef<number[]>([]);
  useEffect(() => {
    if (!stats) return;
    const next = [total("Down"), total("Up"), stats.now],
      p = prev.current;
    if (next[2] > p[2])
      plot((a) => [
        ...a.slice(-29),
        [0, 1].map((i) => Math.max(0, next[i] - p[i]) / (next[2] - p[2])),
      ]);
    prev.current = next;
  }, [stats]);
  async function job(fn: () => Promise<void>) {
    wait(true);
    notify("");
    try {
      await fn();
      updated((x) => x + 1);
    } catch (e) {
      notify((e as Error).message);
    } finally {
      wait(false);
    }
  }
  function control(action: string, codes: string[], port?: number) {
    job(async () => {
      await api("control", { action, codes, port });
      await load();
      notify("Completed · " + action + " · " + codes.length + " locations");
    });
  }
  async function copy(s: string) {
    try {
      await navigator.clipboard.writeText(s);
      notify("Copied to clipboard");
    } catch {
      preview(s);
      show(1);
      notify("Select the text to copy manually");
    }
  }
  async function exported(kind: string, code = "") {
    const e = await api(
      "export?" + new URLSearchParams({ host, prefix, code }),
    );
    return kind === "urls"
      ? e.urls.join("\n")
      : JSON.stringify(
          kind === "all"
            ? { outbounds: e.outbounds, routing: e.routing }
            : code
              ? e.outbounds[0]
              : e.outbounds,
          null,
          2,
        );
  }
  const alert = message && (
    <button className="toast" onClick={() => notify("")}>
      {message} ×
    </button>
  );
  if (!stats)
    return (
      <main className="grid min-h-screen place-items-center p-4">
        {alert}
        <form
          className="card w-full max-w-sm grid gap-5"
          onSubmit={(e) => {
            e.preventDefault();
            const f = Object.fromEntries(new FormData(e.currentTarget));
            job(async () => {
              await api("login", f);
              await load();
            });
          }}
        >
          {brand}
          <h1>Administrator sign in</h1>
          <input
            required
            name="name"
            placeholder="Username"
            autoComplete="username"
          />
          <input
            required
            name="password"
            placeholder="Password"
            type="password"
            autoComplete="current-password"
          />
          <button className="primary" disabled={busy}>
            Sign in
          </button>
        </form>
      </main>
    );
  const visible = rows.filter(
    (r) =>
      (r.Code + " " + names.of(r.Code))
        .toLowerCase()
        .includes(query.toLowerCase()) &&
      (!filter || r.Healthy === (filter === "Online")),
  );
  const targets = selected.length ? selected : rows.map((r) => r.Code);
  const importForm = (
    <section className="card">
      <h2>Tunnel Core configuration</h2>
      <p>
        Import a Psiphon-issued JSON file. Stop all tunnels before replacing it.
      </p>
      <input
        aria-label="Import configuration"
        type="file"
        accept=".json"
        disabled={busy || !!enabled.length}
        onChange={(e) => {
          const f = e.target.files?.[0];
          e.target.value = "";
          if (f)
            job(async () => {
              await api("discover", { config: JSON.parse(await f.text()) });
              await load();
              show(0);
            });
        }}
      />
    </section>
  );
  return (
    <div className="max-w-[1550px] mx-auto px-4 md:px-10 pb-16">
      <header className="flex flex-wrap items-center justify-between gap-4 py-6">
        {brand}
        <nav className="flex gap-1 flex-wrap order-3 lg:order-2">
          {pages.map((p, i) => {
            const Icon = icons[i];
            return (
              <button
                key={p}
                className={page === i ? "current" : ""}
                onClick={() => {
                  show(i);
                  logs("");
                  lines([]);
                }}
              >
                <Icon />
                {p}
              </button>
            );
          })}
        </nav>
        <div className="flex gap-2 lg:order-3">
          <button title="Theme" onClick={() => theme(!dark)}>
            {dark ? <Sun /> : <Moon />}
          </button>
          <button
            title="Sign out"
            onClick={() =>
              job(async () => {
                await api("logout", {});
                clear();
              })
            }
          >
            <LogOut />
          </button>
        </div>
      </header>
      {alert}
      <div className="flex flex-wrap justify-between items-center my-7 gap-3">
        <div>
          <small>NETWORK / {pages[page].toUpperCase()}</small>
          <h1>{page === 0 ? "Tunnel overview" : pages[page]}</h1>
        </div>
        {busy ? (
          <span className="animate-pulse">Working…</span>
        ) : (
          page === 0 && (
            <button
              className="primary"
              disabled={!stats.configured}
              onClick={() =>
                job(async () => {
                  await api("discover", {});
                  await load();
                })
              }
            >
              <Radio />
              Discover regions
            </button>
          )
        )}
      </div>
      <fieldset disabled={busy}>
        {page === 0 && (
          <>
            <div className="grid gap-4 lg:grid-cols-3">
              <section className="card">
                <h2>
                  <Globe2 />
                  Locations
                </h2>
                <b>{rows.length}</b>
                <span>
                  {" "}
                  {enabled.length} enabled · {rows.length - enabled.length}{" "}
                  inactive
                </span>
                <div className="bar">
                  <i
                    style={{
                      width: (100 * active.length) / (rows.length || 1) + "%",
                    }}
                  />
                </div>
                <div className="flex justify-between">
                  <em>● {active.length} online</em>
                  <span>{rows.length - active.length} offline</span>
                </div>
              </section>
              <section className="card">
                <h2>
                  <Activity />
                  Transfer history
                </h2>
                <div className="flex gap-5">
                  <em>
                    <ArrowDownLeft />
                    {bytes(total("Down"))}
                  </em>
                  <span className="text-violet-400">
                    <ArrowUpRight />
                    {bytes(total("Up"))}
                  </span>
                </div>
                <Chart data={series} />
              </section>
              <section className="card">
                <h2>
                  <Network />
                  Server resources
                </h2>
                {[
                  ["CPU", stats.cpu],
                  ["Memory", stats.ram],
                ].map(([k, v]) => (
                  <div key={k}>
                    <div className="flex justify-between">
                      <span>{k}</span>
                      {Number(v).toFixed(1)}%
                    </div>
                    <div className="bar">
                      <i style={{ width: v + "%" }} />
                    </div>
                  </div>
                ))}
              </section>
            </div>
            {!stats.configured ? (
              importForm
            ) : (
              <section className="card mt-5">
                <div className="flex gap-2 flex-wrap mb-5 items-center">
                  <Search size={17} />
                  <input
                    placeholder="Find a country"
                    value={query}
                    onChange={(e) => search(e.target.value)}
                  />
                  <select
                    value={filter}
                    onChange={(e) => filterBy(e.target.value)}
                  >
                    <option value="">All statuses</option>
                    <option>Online</option>
                    <option>Offline</option>
                  </select>
                  <div className="grow" />
                  {["start", "stop", "restart", "test"].map((a) => (
                    <button
                      key={a}
                      disabled={
                        !targets.length ||
                        (a === "test" &&
                          !enabled.some((r) => targets.includes(r.Code)))
                      }
                      onClick={() =>
                        control(
                          a,
                          a === "test"
                            ? targets.filter((c) =>
                                enabled.some((r) => r.Code === c),
                              )
                            : targets,
                        )
                      }
                    >
                      {a[0].toUpperCase() + a.slice(1)}{" "}
                      {selected.length || "all"}
                    </button>
                  ))}
                </div>
                <div className="overflow-auto">
                  <table>
                    <thead>
                      <tr>
                        <th>
                          <input
                            aria-label="Select visible"
                            type="checkbox"
                            checked={
                              !!visible.length &&
                              visible.every((r) => selected.includes(r.Code))
                            }
                            onChange={(e) =>
                              select(
                                e.target.checked
                                  ? visible.map((r) => r.Code)
                                  : [],
                              )
                            }
                          />
                        </th>
                        {[
                          "Location",
                          "Health",
                          "Exit IP",
                          "SOCKS5",
                          "Latency",
                          "Uptime",
                          "↓ / ↑",
                          "Controls",
                        ].map((x) => (
                          <th key={x}>{x}</th>
                        ))}
                      </tr>
                    </thead>
                    <tbody>
                      {visible.map((r) => {
                        const c = r.Code,
                          t = stats.now - r.Started;
                        return (
                          <tr key={c}>
                            <td>
                              <input
                                aria-label={c}
                                type="checkbox"
                                checked={selected.includes(c)}
                                onChange={(e) =>
                                  select(
                                    e.target.checked
                                      ? [...selected, c]
                                      : selected.filter((x) => x !== c),
                                  )
                                }
                              />
                            </td>
                            <td>
                              <strong>
                                {flag(c)} {names.of(c)}
                              </strong>{" "}
                              <span>{c}</span>
                            </td>
                            <td>
                              {r.Healthy ? (
                                <em>● Online</em>
                              ) : !r.Enabled ? (
                                "Disabled"
                              ) : !r.Checked ? (
                                "Connecting"
                              ) : r.Country ? (
                                "Mismatch · " + r.Country
                              ) : (
                                "Offline"
                              )}
                            </td>
                            <td>{(r.Checked && r.IP) || "—"}</td>
                            <td>
                              <button
                                disabled={r.Enabled}
                                title="Change port"
                                onClick={() => {
                                  const n = prompt(
                                    "SOCKS5 port",
                                    String(r.Port),
                                  );
                                  if (n) control("port", [c], Number(n));
                                }}
                              >
                                {r.Port}
                              </button>
                            </td>
                            <td>{r.Healthy ? r.MS + " ms" : "—"}</td>
                            <td>
                              {r.Enabled && r.Started
                                ? Math.floor(t / 3600) +
                                  "h " +
                                  Math.floor((t % 3600) / 60) +
                                  "m"
                                : "—"}
                            </td>
                            <td>
                              {bytes(r.Down)} / {bytes(r.Up)}
                            </td>
                            <td className="flex gap-1">
                              <button
                                title={r.Enabled ? "Stop" : "Start"}
                                onClick={() =>
                                  control(r.Enabled ? "stop" : "start", [c])
                                }
                              >
                                {r.Enabled ? <Square /> : <Play />}
                              </button>
                              <button
                                title="Restart"
                                onClick={() => control("restart", [c])}
                              >
                                <RotateCw />
                              </button>
                              <button
                                title="Test"
                                disabled={!r.Enabled}
                                onClick={() => control("test", [c])}
                              >
                                <Activity />
                              </button>
                              <button
                                title="Copy outbound"
                                disabled={!r.Healthy}
                                onClick={() =>
                                  job(async () => copy(await exported("", c)))
                                }
                              >
                                <Copy />
                              </button>
                              <button
                                title="Logs"
                                onClick={() => {
                                  lines([]);
                                  logs(c);
                                  show(2);
                                }}
                              >
                                <ScrollText />
                              </button>
                            </td>
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                </div>
              </section>
            )}
          </>
        )}
        {page === 1 && (
          <section className="card">
            <h2>Verified outbounds · {active.length}</h2>
            <p>
              Routing uses inbound tags in-CC. Advertised host changes exports
              only.
            </p>
            <div className="flex flex-wrap gap-3">
              <input
                aria-label="Host"
                value={host}
                onChange={(e) => {
                  address(e.target.value);
                  preview("");
                }}
              />
              <input
                aria-label="Prefix"
                value={prefix}
                onChange={(e) => {
                  tag(e.target.value);
                  preview("");
                }}
              />
              {[
                "Copy all",
                "SOCKS5 URLs",
                "Generate routing",
                "Export JSON",
              ].map((k, i) => (
                <button
                  key={k}
                  onClick={() =>
                    job(async () => {
                      const s = await exported(["", "urls", "all", "all"][i]);
                      preview(s);
                      if (i < 2) await copy(s);
                      if (i === 3) {
                        const a = document.createElement("a");
                        a.href = URL.createObjectURL(
                          new Blob([s], { type: "application/json" }),
                        );
                        a.download = "xray.json";
                        a.click();
                        setTimeout(() => URL.revokeObjectURL(a.href), 1000);
                      }
                    })
                  }
                >
                  {i === 3 && <Download />}
                  {k}
                </button>
              ))}
            </div>
            <pre>{output}</pre>
          </section>
        )}
        {page === 2 && (
          <section className="card">
            <h2>{region || "Administrator audit"} · Latest events</h2>
            <pre>{events.join("\n") || "No events yet"}</pre>
          </section>
        )}
        {page === 3 && (
          <div className="grid gap-4 lg:grid-cols-2">
            {importForm}
            <form
              className="card grid gap-3"
              onSubmit={(e) => {
                e.preventDefault();
                const f = Object.fromEntries(new FormData(e.currentTarget));
                job(async () => {
                  await api("credentials", f);
                  clear();
                });
              }}
            >
              <h2>
                <KeyRound />
                Change credentials
              </h2>
              <input
                required
                name="current"
                type="password"
                placeholder="Current password"
              />
              <input required name="name" placeholder="New username" />
              <input
                required
                name="password"
                type="password"
                minLength={14}
                placeholder="New password · 14+ characters"
              />
              <button>Save and sign out</button>
            </form>
            <section className="card">
              <h2>API tokens · 30 days</h2>
              {["read", "operate", "revoke"].map((scope) => (
                <button
                  key={scope}
                  onClick={() =>
                    job(async () => {
                      if (scope === "revoke") {
                        await api("revoke", {});
                        secret("");
                      } else secret((await api("token", { scope })).token);
                    })
                  }
                >
                  {scope === "revoke" ? "Revoke all" : "Issue " + scope}
                </button>
              ))}
              <pre>{token}</pre>
            </section>
          </div>
        )}
      </fieldset>
    </div>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
