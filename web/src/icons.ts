// Logos make a diagram readable at a glance. They only come from the name of an
// image or a program: what is not known here gets the sign of its kind.
import {
  siApache, siAuthelia, siAuthentik, siCaddy, siClickhouse, siDocker, siElasticsearch, siForgejo, siGitea, siGrafana, siHomeassistant,
  siImmich, siInfluxdb, siJellyfin, siKeycloak, siMariadb, siMinio, siMongodb, siMysql, siN8n, siNextcloud, siNginx, siNtfy, siPihole,
  siPlex, siPodman, siPortainer, siPostgresql, siPrometheus, siRabbitmq, siRedis, siTraefikproxy, siUptimekuma, siVaultwarden, siWireguard,
} from "simple-icons";
import type { Node } from "./scan.ts";

export interface Icon {
  path: string;
  color: string;
}

const known: [pattern: RegExp, icon: { path: string; hex: string }][] = [
  [/caddy/, siCaddy], [/nginx/, siNginx], [/traefik/, siTraefikproxy], [/apache2|httpd/, siApache],
  [/postgres|pgvector|timescale/, siPostgresql], [/mariadb/, siMariadb], [/mysql/, siMysql], [/mongo/, siMongodb], [/redis|valkey/, siRedis],
  [/clickhouse/, siClickhouse], [/influx/, siInfluxdb], [/elasticsearch/, siElasticsearch], [/minio/, siMinio], [/rabbitmq/, siRabbitmq],
  [/grafana/, siGrafana], [/prometheus|node-exporter/, siPrometheus], [/uptime-kuma/, siUptimekuma], [/ntfy/, siNtfy],
  [/authelia/, siAuthelia], [/authentik/, siAuthentik], [/keycloak/, siKeycloak], [/vaultwarden/, siVaultwarden],
  [/nextcloud/, siNextcloud], [/immich/, siImmich], [/jellyfin/, siJellyfin], [/plex/, siPlex], [/home-?assistant/, siHomeassistant],
  [/gitea/, siGitea], [/forgejo/, siForgejo], [/n8n/, siN8n], [/pihole/, siPihole], [/portainer/, siPortainer],
  [/^wg-quick|wireguard/, siWireguard], [/^docker/, siDocker], [/^podman/, siPodman],
];

const cube = "M12 1.5 21.5 7v10L12 22.5 2.5 17V7L12 1.5Zm0 2.3L5.6 7.5 12 11.2l6.4-3.7L12 3.8ZM4.5 9.2v6.6l6.5 3.8v-6.7L4.5 9.2Zm15 0L13 12.9v6.7l6.5-3.8V9.2Z";
const drum = "M12 2c4.7 0 8 1.4 8 3.5v13c0 2.1-3.3 3.5-8 3.5s-8-1.4-8-3.5v-13C4 3.400 7.300 2 12 2Zm6 6.300c-1.500.500-3.600.900-6 .900s-4.500-.400-6-.900V12c.300.500 2.500 1.500 6 1.500s5.700-1 6-1.500V8.300ZM6 14.800v3.500c.300.600 2.500 1.700 6 1.700s5.700-1.100 6-1.700v-3.500c-1.500.500-3.600.800-6 .800s-4.500-.300-6-.800Z";
const prompt = "M3 3h18a1.500 1.500 0 0 1 1.500 1.500v15A1.500 1.500 0 0 1 21 21H3a1.500 1.500 0 0 1-1.500-1.500v-15A1.500 1.500 0 0 1 3 3Zm.500 2v14h17V5h-17Zm2.700 3.200L7.600 6.800 12.300 11.500 7.600 16.200 6.200 14.800 9.500 11.500 6.200 8.200ZM12.500 14.500H18v2h-5.500v-2Z";
const cloud = "M7 19a5 5 0 0 1-.700-9.950A6.500 6.500 0 0 1 18.800 10.500 4.300 4.300 0 0 1 18 19H7Zm0-2h11a2.300 2.300 0 0 0 .100-4.600l-1.100-.050-.150-1.100a4.500 4.500 0 0 0-8.700-.900l-.300.750-.800-.050A3 3 0 0 0 7 17Z";

export function icon(node: Node): Icon {
  const image = node.attributes.image?.replace(/[:@][^/]*$/, "").split("/").at(-1);
  const name = (image ?? node.name).toLowerCase();
  const found = known.find(([p]) => p.test(name));
  if (found) return { path: found[1].path, color: `#${found[1].hex}` };
  const path = node.attributes.datastore ? drum : node.kind === "container" ? cube : node.kind === "external" ? cloud : prompt;
  return { path, color: "#5b6472" };
}
