// Turns a scan into one drawing: what is linked, with what belongs together in a
// frame. What is left out is listed, never dropped in silence.
import ELK, { type ElkExtendedEdge, type ElkNode } from "elkjs/lib/elk.bundled.js";
import { reach, shortName, trouble, type Edge, type Node, type Scan } from "./scan.ts";

export interface Card {
  node: Node;
  title: string;
  group: string; // "" for none
  sites: Node[]; // for a proxy, one row each
  ports: { text: string; open: boolean }[];
  trouble?: string;
  idle: boolean;
}

export interface Line {
  id: string;
  from: string;
  site?: string; // the row it starts from
  to: string;
}

export interface Diagram {
  groups: { id: string; title: string }[];
  cards: Map<string, Card>;
  lines: Line[];
  hidden: Node[];
}

/** The frame of the services that run without a container. */
const system = "services";

export function build(scan: Scan): Diagram {
  const kind = (id: string) => scan.nodes.get(id)!.kind;
  // Being started by a timer or having talked to some address says little.
  const minor = (e: Edge) => e.kind === "triggers" || (e.kind === "connects_to" && kind(e.to) === "external");
  const edges = scan.edges.filter((e) => !minor(e));
  const linked = new Set(edges.flatMap((e) => [e.from, e.to]));
  const proxies = new Set(edges.filter((e) => e.kind === "served_by").map((e) => e.to));

  const shown = (n: Node): boolean => {
    if (n.kind === "domain" || n.kind === "project" || n.kind === "job") return false; // sites are rows, projects frames
    if (linked.has(n.id) || n.listens.length > 0 || trouble(n)) return true;
    return n.kind === "container" || (n.kind === "unit" && !scan.out.has(n.id) && !scan.in.has(n.id));
  };

  const cards = new Map<string, Card>();
  for (const node of scan.nodes.values()) {
    if (!shown(node)) continue;
    const project = node.parent ? scan.nodes.get(node.parent) : undefined;
    const alone = node.kind === "external" || proxies.has(node.id);
    cards.set(node.id, {
      node,
      title: title(node, project),
      group: project?.id ?? (alone || node.kind === "container" ? "" : system),
      sites: sites(scan, node),
      ports: portsOf(node),
      trouble: trouble(node),
      idle: node.state !== undefined && node.state !== "running" && !trouble(node),
    });
  }

  const lines = new Map<string, Line>();
  for (const e of edges) {
    const from = cards.get(e.from);
    if (!from || !cards.has(e.to) || e.from === e.to) continue;
    const rows = e.kind === "routes_to" ? from.sites.filter((s) => e.domains.includes(s.name)) : [];
    for (const site of rows.length ? rows : [undefined]) {
      const id = `${e.from}|${site?.id ?? ""}|${e.to}`;
      lines.set(id, { id, from: e.from, site: site?.id, to: e.to });
    }
  }

  const used = new Set([...cards.values()].map((c) => c.group));
  const groups = [...used].filter(Boolean).map((id) => ({ id, title: id === system ? "Services of the machine" : scan.nodes.get(id)!.name }));
  const drawn = (n: Node) => cards.has(n.id) || used.has(n.id) || (scan.out.get(n.id) ?? []).some((e) => e.kind === "served_by" && cards.has(e.to));
  return { groups, cards, lines: [...lines.values()], hidden: [...scan.nodes.values()].filter((n) => !drawn(n)) };
}

/** The frame already says "myapp": "myapp-web-1" is "web". */
function title(node: Node, project?: Node): string {
  const name = shortName(node);
  if (!project || !name.startsWith(`${project.name}-`)) return name;
  return name.slice(project.name.length + 1).replace(/-1$/, "") || name;
}

/** The domains of a proxy, those that lead to the same place next to each other. */
function sites(scan: Scan, proxy: Node): Node[] {
  const domains = (scan.in.get(proxy.id) ?? []).filter((e) => e.kind === "served_by").map((e) => scan.nodes.get(e.from)!);
  const routes = (scan.out.get(proxy.id) ?? []).filter((e) => e.kind === "routes_to");
  const targets = (d: Node) => routes.filter((e) => e.domains.includes(d.name)).map((e) => e.to).sort().join() || "\uffff";
  return domains.sort((a, b) => targets(a).localeCompare(targets(b)) || a.name.localeCompare(b.name));
}

/** "::" and "0.0.0.0" of one port are the same to a reader. */
function portsOf(node: Node): Card["ports"] {
  const found = new Map<string, boolean>();
  for (const l of [...node.listens].sort((a, b) => a.port - b.port)) {
    const text = l.protocol === "tcp" ? String(l.port) : `${l.port}/${l.protocol}`;
    found.set(text, found.get(text) || reach(l.address) !== "machine");
  }
  // 443/udp next to 443 is only HTTP/3.
  return [...found].filter(([text]) => !(text.endsWith("/udp") && found.has(text.slice(0, -4)))).map(([text, open]) => ({ text, open }));
}

/** The cards that requests to a card, or to one site of it, reach. */
export function downstream(diagram: Diagram, id: string, site?: string): { cards: Set<string>; lines: Set<string> } {
  const cards = new Set([id]);
  const lines = new Set<string>();
  const queue = [id];
  for (let at = queue.shift(); at !== undefined; at = queue.shift()) {
    for (const l of diagram.lines) {
      if (l.from !== at || (at === id && site && l.site !== site)) continue;
      lines.add(l.id);
      if (!cards.has(l.to)) queue.push(l.to);
      cards.add(l.to);
    }
  }
  return { cards, lines };
}

// Placing

export interface Box {
  x: number;
  y: number;
  width: number;
  height: number;
}

export interface Placed {
  width: number;
  height: number;
  boxes: Map<string, Box>; // of cards and frames
  paths: Map<string, string>; // of lines
}

export const head = 56; // height of a card without rows
export const line = 30; // height of a row
const shownPorts = 3;

export const portText = (c: Card) => {
  const more = c.ports.length - shownPorts;
  return { ports: c.ports.slice(0, shownPorts), more: more > 0 ? `+${more}` : "" };
};

export async function place(d: Diagram, measure: (text: string, font: "title" | "small") => number): Promise<Placed> {
  const own = (c: Card) => {
    const { ports, more } = portText(c);
    const small = c.trouble ? "Keeps stopping" : [...ports.map((p) => p.text), more].join("  ");
    const texts = [measure(c.title, "title") + 76, measure(small, "small") + 78, ...c.sites.map((s) => measure(s.name, "small") + 34)];
    return { width: Math.ceil(Math.min(340, Math.max(132, ...texts))), height: head + (c.sites.length ? c.sites.length * line + 8 : 0) };
  };
  // Those without links between them make a list, which reads better aligned.
  const widest = Math.max(0, ...[...d.cards.values()].filter((c) => c.group === system).map((c) => own(c).width));
  const size = (c: Card) => (c.group === system ? { ...own(c), width: widest } : own(c));
  const child = (c: Card): ElkNode => {
    const { width, height } = size(c);
    const at = (y: number, x: number) => ({ width: 0, height: 0, x, y });
    return {
      id: c.node.id,
      width,
      height,
      layoutOptions: { "elk.portConstraints": "FIXED_POS" },
      ports: [
        { id: `in ${c.node.id}`, ...at(head / 2, 0), layoutOptions: { "elk.port.side": "WEST" } },
        { id: `out ${c.node.id}`, ...at(head / 2, width), layoutOptions: { "elk.port.side": "EAST" } },
        ...c.sites.map((s, i) => ({ id: `site ${s.id}`, ...at(head + (i + 0.5) * line, width), layoutOptions: { "elk.port.side": "EAST" } })),
      ],
    };
  };
  const cards = [...d.cards.values()];
  const graph: ElkNode = {
    id: "root",
    layoutOptions: {
      "elk.algorithm": "layered",
      "elk.direction": "RIGHT",
      "elk.hierarchyHandling": "INCLUDE_CHILDREN",
      "elk.edgeRouting": "ORTHOGONAL",
      "elk.json.edgeCoords": "ROOT",
      "elk.json.shapeCoords": "ROOT",
      "elk.padding": "[top=8,left=8,bottom=8,right=8]",
      "elk.spacing.nodeNode": "22",
      "elk.spacing.componentComponent": "32",
      "elk.spacing.edgeNode": "18",
      "elk.spacing.edgeEdge": "10",
      "elk.layered.spacing.nodeNodeBetweenLayers": "56",
      "elk.layered.spacing.edgeNodeBetweenLayers": "20",
      "elk.layered.spacing.edgeEdgeBetweenLayers": "10",
      "elk.layered.nodePlacement.strategy": "NETWORK_SIMPLEX",
      "elk.layered.thoroughness": "20",
    },
    children: [
      ...cards.filter((c) => !c.group).map(child),
      ...d.groups.map((g) => ({
        id: g.id,
        layoutOptions: { "elk.padding": "[top=46,left=18,bottom=18,right=18]" },
        children: cards.filter((c) => c.group === g.id).map(child),
      })),
    ],
    edges: d.lines.map((l) => ({ id: l.id, sources: [l.site ? `site ${l.site}` : `out ${l.from}`], targets: [`in ${l.to}`] })),
  };
  const done = await new ELK().layout(graph);

  const boxes = new Map<string, Box>();
  const paths = new Map<string, string>();
  const read = (n: ElkNode) => {
    if (n !== done) boxes.set(n.id, { x: n.x!, y: n.y!, width: n.width!, height: n.height! });
    n.edges?.forEach((e: ElkExtendedEdge) => {
      const s = e.sections![0]!;
      paths.set(e.id, rounded([s.startPoint, ...(s.bendPoints ?? []), s.endPoint]));
    });
    n.children?.forEach(read);
  };
  read(done);
  return { width: done.width!, height: done.height!, boxes, paths };
}

type Point = { x: number; y: number };

function rounded(points: Point[]): string {
  const toward = (a: Point, b: Point, by: number) => {
    const length = Math.hypot(b.x - a.x, b.y - a.y) || 1;
    return `${a.x + ((b.x - a.x) / length) * by} ${a.y + ((b.y - a.y) / length) * by}`;
  };
  let path = `M${points[0]!.x} ${points[0]!.y}`;
  for (let i = 1; i < points.length - 1; i++) {
    const [a, p, b] = [points[i - 1]!, points[i]!, points[i + 1]!];
    const by = Math.min(10, Math.hypot(p.x - a.x, p.y - a.y) / 2, Math.hypot(b.x - p.x, b.y - p.y) / 2);
    path += ` L${toward(p, a, by)} Q${p.x} ${p.y} ${toward(p, b, by)}`;
  }
  const end = points.at(-1)!;
  return `${path} L${end.x} ${end.y}`;
}
