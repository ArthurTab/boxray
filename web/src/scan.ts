// What the page knows about a scan. It only relies on the public JSON format: a
// kind, state or attribute that it has never seen is shown as it is.

export interface Listen {
  address: string;
  port: number;
  protocol: string;
}

export interface Node {
  id: string;
  kind: string;
  name: string;
  parent?: string;
  state?: string;
  listens: Listen[];
  attributes: Record<string, string>;
}

export interface Edge {
  id: string;
  from: string;
  to: string;
  kind: string;
  confidence: string;
  domains: string[];
  evidence: { collector: string; detail: string }[];
}

interface Diagnostic {
  level: string;
  collector?: string;
  message: string;
}

export interface Scan {
  host: { name: string; os: string; arch: string };
  scan: { started_at: string; transport: string; elevated: boolean };
  nodes: Map<string, Node>;
  edges: Edge[];
  out: Map<string, Edge[]>;
  in: Map<string, Edge[]>;
  collectors: { name: string; status: string }[];
  diagnostics: Diagnostic[];
}

const list = (v: unknown): any[] => (Array.isArray(v) ? v.filter((x) => x && typeof x === "object") : []);

/** Reads a result of boxray. Throws an Error whose message is meant for the user. */
export function parse(text: string): Scan {
  let raw: any;
  try {
    raw = JSON.parse(text);
  } catch {
    throw new Error("This file is not valid JSON. Choose the file that boxray scan -o wrote.");
  }
  const version = raw?.schema_version;
  if (typeof version !== "string" || !Array.isArray(raw.nodes)) {
    throw new Error("This file is not a boxray result. Choose the file that boxray scan -o wrote.");
  }
  if (!version.startsWith("1.")) {
    throw new Error(`This result has format ${version}, and this page reads format 1. Use the boxray that wrote it.`);
  }
  const nodes = new Map<string, Node>();
  for (const n of list(raw.nodes)) {
    nodes.set(n.id, { ...n, name: String(n.name), listens: list(n.listens), attributes: n.attributes ?? {} });
  }
  const edges: Edge[] = list(raw.edges)
    .filter((e) => nodes.has(e.from) && nodes.has(e.to))
    .map((e) => ({ ...e, domains: e.domains ?? [], evidence: list(e.evidence) }));
  return {
    host: raw.host ?? {},
    scan: raw.scan ?? {},
    nodes,
    edges,
    out: Map.groupBy(edges, (e) => e.from),
    in: Map.groupBy(edges, (e) => e.to),
    collectors: list(raw.collectors),
    diagnostics: list(raw.diagnostics),
  };
}

// Sites

export interface Step {
  node: Node;
  edge: Edge;
  next: Step[];
}

export interface Site {
  domains: Node[];
  steps: Step[]; // the proxies that serve it
}

/** The domains, each with its way through the machine. Those that share one are together. */
export function sites(scan: Scan): Site[] {
  const found = new Map<string, Site>();
  for (const domain of scan.nodes.values()) {
    if (domain.kind !== "domain") continue;
    const steps = follow(scan, domain);
    const answered = steps.every((s) => s.next.length === 0);
    const key = answered ? domain.id : JSON.stringify(steps, (k, v) => (k === "edge" ? undefined : k === "node" ? v.id : v));
    const site = found.get(key);
    if (site) site.domains.push(domain);
    else found.set(key, { domains: [domain], steps });
  }
  const length = (s: Site) => (s.steps.some((p) => p.next.length > 0) ? 0 : 1);
  return [...found.values()].sort((a, b) => length(a) - length(b));
}

function follow(scan: Scan, domain: Node): Step[] {
  const expanded = new Set<string>(); // each node once: loops end, and shared parts stay small
  const step = (edge: Edge, first: boolean): Step => {
    const node = scan.nodes.get(edge.to)!;
    if (expanded.has(node.id)) return { node, edge, next: [] };
    expanded.add(node.id);
    let out = scan.out.get(node.id) ?? [];
    const own = out.filter((e) => e.kind === "routes_to" && e.domains.includes(domain.name));
    // A first proxy serves many sites. One behind it often names none.
    if (first) out = own;
    else if (own.length > 0) out = out.filter((e) => e.kind !== "routes_to" || own.includes(e));
    return { node, edge, next: out.map((e) => step(e, false)) };
  };
  return (scan.out.get(domain.id) ?? []).map((e) => step(e, true));
}

// Ports

export type Reach = "network" | "address" | "machine";

export interface Port {
  port: number;
  protocol: string;
  addresses: string[];
  reach: Reach;
  node: Node;
}

const reaches: Reach[] = ["network", "address", "machine"];

export function reach(address: string): Reach {
  const a = address.replace(/^::ffff:/i, "").replace(/%.*$/, "");
  if (a === "*" || a === "0.0.0.0" || a === "::" || a === "") return "network";
  return a === "::1" || a.startsWith("127.") ? "machine" : "address";
}

/** The ports in use, the most reachable first. */
export function ports(scan: Scan): Port[] {
  const found = new Map<string, Port>();
  for (const node of scan.nodes.values()) {
    for (const l of node.listens) {
      const key = `${l.port}/${l.protocol}/${node.id}`;
      const r = reach(l.address);
      const p = found.get(key);
      if (!p) {
        found.set(key, { port: l.port, protocol: l.protocol, addresses: [l.address], reach: r, node });
      } else {
        p.addresses.push(l.address);
        if (reaches.indexOf(r) < reaches.indexOf(p.reach)) p.reach = r;
      }
    }
  }
  return [...found.values()].sort(
    (a, b) => reaches.indexOf(a.reach) - reaches.indexOf(b.reach) || a.port - b.port || a.protocol.localeCompare(b.protocol),
  );
}

// Problems

export interface Problem {
  serious: boolean;
  text: string;
  source?: string;
  node?: Node;
}

const broken: Record<string, string> = {
  failed: "has failed.",
  "auto-restart": "keeps stopping: systemd was waiting to start it again.",
  restarting: "keeps stopping: it was being started again.",
  dead: "is dead and could not be removed.",
};

export function problems(scan: Scan): Problem[] {
  const found: Problem[] = [];
  for (const node of scan.nodes.values()) {
    const text = broken[node.state ?? ""];
    // "dead" is the normal state of a unit that is stopped.
    if (text && (node.state !== "dead" || node.kind === "container")) found.push({ serious: true, text, node });
  }
  if (scan.scan.elevated === false) {
    found.push({ serious: true, text: "This scan ran without administrator rights, so parts of the machine are missing. Scan again with --ask-sudo-password." });
  }
  for (const c of scan.collectors) {
    if (c.status === "failed") found.push({ serious: true, text: "Could not be read at all.", source: c.name });
  }
  for (const d of scan.diagnostics) found.push({ serious: d.level !== "info", text: d.message, source: d.collector });
  return found.sort((a, b) => Number(b.serious) - Number(a.serious));
}

// Map

export interface Placed {
  node: Node;
  column: number;
  row: number;
}

/** Places the linked nodes in columns, so that links go to the right, loops aside. */
export function layout(scan: Scan): Map<string, Placed> {
  const linked = [...scan.nodes.values()].filter((n) => scan.out.has(n.id) || scan.in.has(n.id));
  const column = new Map<string, number>();
  const open = new Set<string>();
  // The longest way to the end, so that databases line up on the right.
  const order: string[] = [];
  const visit = (id: string) => {
    if (column.has(id) || open.has(id)) return;
    open.add(id);
    for (const e of scan.out.get(id) ?? []) visit(e.to);
    open.delete(id);
    column.set(id, 0);
    order.push(id);
  };
  for (const n of [...linked].sort((a, b) => Number(scan.in.has(a.id)) - Number(scan.in.has(b.id)))) visit(n.id);
  // order is now reversed: a node comes after those it leads to, loops aside.
  const rank = new Map(order.map((id, i) => [id, i]));
  for (const id of order.toReversed()) {
    for (const e of scan.out.get(id) ?? []) {
      if (rank.get(e.to)! < rank.get(id)!) column.set(e.to, Math.max(column.get(e.to)!, column.get(id)! + 1));
    }
  }

  const columns: string[][] = [];
  for (const n of linked) (columns[column.get(n.id)!] ??= []).push(n.id);
  const y = new Map<string, number>();
  const spread = (ids: string[]) => ids.forEach((id, i) => y.set(id, i - (ids.length - 1) / 2));
  columns.forEach(spread);
  // Each node moves toward the middle of its neighbours, which untangles links.
  for (let i = 0; i < 12; i++) {
    for (const ids of i % 2 ? columns.toReversed() : columns) {
      const middle = new Map(
        ids.map((id) => {
          const near = [...(scan.in.get(id) ?? []).map((e) => e.from), ...(scan.out.get(id) ?? []).map((e) => e.to)];
          return [id, near.reduce((sum, n) => sum + y.get(n)!, 0) / near.length];
        }),
      );
      ids.sort((a, b) => middle.get(a)! - middle.get(b)!);
      spread(ids);
    }
  }
  const top = Math.min(0, ...y.values());
  return new Map(linked.map((n) => [n.id, { node: n, column: column.get(n.id)!, row: y.get(n.id)! - top }]));
}

// Words

const kinds: Record<string, [one: string, many: string]> = {
  container: ["Container", "Containers"],
  unit: ["Service", "Services"],
  process: ["Program", "Programs"],
  domain: ["Domain", "Domains"],
  job: ["Scheduled job", "Scheduled jobs"],
  external: ["Outside this machine", "Outside this machine"],
  project: ["Project", "Projects"],
};
export const kindName = (kind: string, many = false) => kinds[kind]?.[many ? 1 : 0] ?? words(kind);

const links: Record<string, [forward: string, backward: string]> = {
  served_by: ["Served by", "Serves"],
  routes_to: ["Sends requests to", "Gets requests from"],
  connects_to: ["Connects to", "Is contacted by"],
  depends_on: ["Depends on", "Is needed by"],
  triggers: ["Starts", "Is started by"],
};
export const linkName = (kind: string, backward = false) => links[kind]?.[backward ? 1 : 0] ?? (backward ? `${words(kind)} (from)` : words(kind));

const confidences: Record<string, string> = {
  observed: "seen working during the scan",
  declared: "written in a configuration",
  inferred: "deduced from a setting",
};
export const confidenceName = (c: string) => confidences[c] ?? c;

export function words(s: string): string {
  const t = s.replaceAll("_", " ");
  return t.charAt(0).toUpperCase() + t.slice(1);
}

/** Without the ending that nearly all services share. */
export const shortName = (n: Node) => (n.kind === "unit" ? n.name.replace(/\.service$/, "") : n.name);
