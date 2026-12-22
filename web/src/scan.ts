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

// Ports

export type Reach = "network" | "address" | "machine";

export function reach(address: string): Reach {
  const a = address.replace(/^::ffff:/i, "").replace(/%.*$/, "");
  if (a === "*" || a === "0.0.0.0" || a === "::" || a === "") return "network";
  return a === "::1" || a.startsWith("127.") ? "machine" : "address";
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

/** Says what is wrong with a node, or nothing. */
export function trouble(node: Node): string | undefined {
  // "dead" is the normal state of a unit that is stopped.
  return node.state === "dead" && node.kind !== "container" ? undefined : broken[node.state ?? ""];
}

export function problems(scan: Scan): Problem[] {
  const found: Problem[] = [];
  for (const node of scan.nodes.values()) {
    const text = trouble(node);
    if (text) found.push({ serious: true, text, node });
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
