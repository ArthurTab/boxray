import { expect, test } from "bun:test";
import { layout, parse, ports, problems, reach, sites, type Step } from "./scan.ts";

const node = (kind: string, name: string, more = {}) => ({ id: `${kind}:${name}`, kind, name, ...more });
const edge = (from: string, kind: string, to: string, domains?: string[]) => ({
  id: `${from}|${kind}|${to}`, from, to, kind, confidence: "declared", evidence: [], ...(domains && { domains }),
});
const listen = (address: string, port: number) => ({ address, port, protocol: "tcp" });

const example = (more = {}) =>
  parse(
    JSON.stringify({
      schema_version: "1.7",
      scan: { elevated: true },
      nodes: [
        node("domain", "a.example.com"), node("domain", "b.example.com"), node("domain", "www.example.com"), node("domain", "c.example.com"),
        node("unit", "caddy.service", { listens: [listen("*", 443)] }),
        node("container", "web", { listens: [listen("127.0.0.1", 80), listen("0.0.0.0", 80)] }),
        node("container", "api", { state: "restarting" }), node("container", "db", { listens: [listen("10.0.0.1", 5432)] }),
        node("container", "other"), node("robot", "new", { state: "dead" }),
      ],
      edges: [
        ...["a", "b", "c", "www"].map((d) => edge(`domain:${d}.example.com`, "served_by", "unit:caddy.service")),
        edge("unit:caddy.service", "routes_to", "container:web", ["a.example.com", "b.example.com"]),
        edge("unit:caddy.service", "routes_to", "container:other", ["c.example.com"]),
        edge("container:web", "routes_to", "container:api"), edge("container:api", "depends_on", "container:db"),
        edge("container:api", "connects_to", "container:web"), // a loop
        edge("container:api", "connects_to", "container:gone"),
      ],
      ...more,
    }),
  );

const show = (steps: Step[]): string => steps.map((s) => s.node.name + (s.next.length ? `>(${show(s.next)})` : "")).join(" ");

test("sites follow their own route to the end", () => {
  expect(sites(example()).map((s) => `${s.domains.map((d) => d.name)}: ${show(s.steps)}`)).toEqual([
    "a.example.com,b.example.com: caddy.service>(web>(api>(db web)))",
    "c.example.com: caddy.service>(other)",
    "www.example.com: caddy.service",
  ]);
});

test("ports are grouped and sorted by reach", () => {
  expect(ports(example()).map((p) => `${p.port} ${p.reach} ${p.addresses}`)).toEqual([
    "80 network 127.0.0.1,0.0.0.0", "443 network *", "5432 address 10.0.0.1",
  ]);
  expect(["::1", "::ffff:127.0.0.1", "127.0.0.53%lo", "::", "fe80::1"].map(reach)).toEqual(["machine", "machine", "machine", "network", "address"]);
});

test("problems put what is broken first", () => {
  const scan = example({ diagnostics: [{ level: "info", message: "fyi" }, { level: "warning", message: "look" }], scan: { elevated: false } });
  expect(problems(scan).map((p) => p.node?.name ?? p.text.slice(0, 9))).toEqual(["api", "This scan", "look", "fyi"]);
});

test("the map goes from left to right", () => {
  const placed = layout(example());
  const column = (id: string) => placed.get(id)!.column;
  expect(["domain:a.example.com", "unit:caddy.service", "container:web", "container:api", "container:db"].map(column)).toEqual([0, 1, 2, 3, 4]);
  expect(placed.has("robot:new")).toBe(false);
  expect(new Set([...placed.values()].map((p) => `${p.column} ${p.row}`)).size).toBe(placed.size);
  expect(layout(parse('{"schema_version":"1.0","nodes":[]}')).size).toBe(0);
});

test("other files are refused with a reason", () => {
  expect(() => parse("<html>")).toThrow("not valid JSON");
  expect(() => parse("null")).toThrow("not a boxray result");
  expect(() => parse('{"schema_version":"2.0","nodes":[]}')).toThrow("format 2.0");
});
