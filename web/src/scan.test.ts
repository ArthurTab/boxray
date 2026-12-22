import { expect, test } from "bun:test";
import { build, downstream, place } from "./diagram.ts";
import { parse, problems, reach } from "./scan.ts";

const node = (kind: string, name: string, more = {}) => ({ id: `${kind}:${name}`, kind, name, ...more });
const edge = (from: string, kind: string, to: string, domains?: string[]) => ({
  id: `${from}|${kind}|${to}`, from, to, kind, confidence: "declared", evidence: [], ...(domains && { domains }),
});
const listen = (address: string, port: number, protocol = "tcp") => ({ address, port, protocol });
const inApp = { parent: "project:app" };

const example = (more = {}) =>
  parse(
    JSON.stringify({
      schema_version: "1.7",
      scan: { elevated: true },
      nodes: [
        ...["b", "a", "www", "c"].map((d) => node("domain", `${d}.example.com`)),
        node("project", "app"), node("job", "backup"), node("external", "192.0.2.1:443"), node("external", "db.example.net:5432"),
        node("unit", "caddy.service", { listens: [listen("*", 443), listen("*", 443, "udp"), listen("127.0.0.1", 2019)] }),
        node("unit", "ssh.service", { listens: [listen("::", 22)] }), node("unit", "talks.service"),
        node("container", "app-web-1", inApp), node("container", "app-api-1", { ...inApp, state: "restarting" }), node("container", "app-db-1", inApp),
        node("container", "other"), node("robot", "new", { state: "dead" }),
      ],
      edges: [
        ...["a", "b", "c", "www"].map((d) => edge(`domain:${d}.example.com`, "served_by", "unit:caddy.service")),
        edge("unit:caddy.service", "routes_to", "container:app-web-1", ["a.example.com", "b.example.com"]),
        edge("unit:caddy.service", "routes_to", "container:other", ["c.example.com"]),
        edge("container:app-web-1", "routes_to", "container:app-api-1"), edge("container:app-api-1", "depends_on", "container:app-db-1"),
        edge("container:app-api-1", "connects_to", "container:app-db-1"),
        edge("container:app-api-1", "connects_to", "container:app-web-1"), // a loop
        edge("container:other", "depends_on", "external:db.example.net:5432"),
        edge("unit:talks.service", "connects_to", "external:192.0.2.1:443"),
        edge("container:app-api-1", "connects_to", "container:gone"),
      ],
      ...more,
    }),
  );

test("the diagram groups what belongs together and lists what it leaves out", () => {
  const d = build(example());
  expect([...d.cards.values()].map((c) => `${c.group}/${c.title}`)).toEqual([
    "/db.example.net:5432", "/caddy", "services/ssh", "project:app/web", "project:app/api", "project:app/db", "/other",
  ]);
  expect(d.hidden.map((n) => n.name)).toEqual(["backup", "192.0.2.1:443", "talks.service", "new"]);
  const caddy = d.cards.get("unit:caddy.service")!;
  expect(caddy.sites.map((s) => s.name)).toEqual(["a.example.com", "b.example.com", "c.example.com", "www.example.com"]);
  expect(caddy.ports).toEqual([{ text: "443", open: true }, { text: "2019", open: false }]);
  expect(d.lines.length).toBe(7); // two ways to know that api needs db make one
});

test("a site only leads to its own programs", () => {
  const d = build(example());
  const names = (site?: string) => [...downstream(d, "unit:caddy.service", site).cards].slice(1).map((id) => d.cards.get(id)!.title);
  expect(names("domain:c.example.com")).toEqual(["other", "db.example.net:5432"]);
  expect(names("domain:a.example.com")).toEqual(["web", "api", "db"]);
  expect(names("domain:www.example.com")).toEqual([]);
});

test("everything gets a place, and cards stay in their frame", async () => {
  const d = build(example());
  const placed = await place(d, (text) => text.length * 7);
  for (const c of d.cards.values()) {
    const box = placed.boxes.get(c.node.id)!;
    const frame = c.group ? placed.boxes.get(c.group)! : { x: 0, y: 0, width: placed.width, height: placed.height };
    expect(box.x >= frame.x && box.y >= frame.y && box.x + box.width <= frame.x + frame.width && box.y + box.height <= frame.y + frame.height).toBe(true);
  }
  expect(placed.paths.size).toBe(d.lines.length);
  expect((await place(build(parse('{"schema_version":"1.0","nodes":[]}')), () => 0)).boxes.size).toBe(0);
});

test("addresses", () => {
  expect(["::1", "::ffff:127.0.0.1", "127.0.0.53%lo", "::", "fe80::1"].map(reach)).toEqual(["machine", "machine", "machine", "network", "address"]);
});

test("problems put what is broken first", () => {
  const scan = example({ diagnostics: [{ level: "info", message: "fyi" }, { level: "warning", message: "look" }], scan: { elevated: false } });
  expect(problems(scan).map((p) => p.node?.name ?? p.text.slice(0, 9))).toEqual(["app-api-1", "This scan", "look", "fyi"]);
});

test("other files are refused with a reason", () => {
  expect(() => parse("<html>")).toThrow("not valid JSON");
  expect(() => parse("null")).toThrow("not a boxray result");
  expect(() => parse('{"schema_version":"2.0","nodes":[]}')).toThrow("format 2.0");
});
