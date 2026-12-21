<script setup lang="ts">
import { computed, ref } from "vue";
import { ports, shortName, type Node, type Reach, type Scan } from "./scan.ts";

const props = defineProps<{ scan: Scan }>();
defineEmits<{ select: [node: Node] }>();
const query = ref("");
const groups = computed(() => {
  const q = query.value.trim().toLowerCase();
  const all = ports(props.scan).filter((p) => !q || String(p.port).startsWith(q) || p.node.name.toLowerCase().includes(q));
  const group = (reach: Reach, title: string, note: string) => ({ reach, title, note, ports: all.filter((p) => p.reach === reach) });
  return [
    group("network", "Open on every network", "Other machines can reach these, unless a firewall stops them."),
    group("address", "Open on one address", "Only the network of that address, such as a VPN, can reach these."),
    group("machine", "Only from the machine itself", "Nothing outside can reach these directly."),
  ].filter((g) => g.ports.length);
});
</script>

<template>
  <p class="note">
    boxray sees what listens, not what a firewall or a router lets through. Ports used only between containers are not listed, and those
    without a known program are in Problems.
  </p>
  <label class="filter">Filter by port or name <input v-model="query" type="search" autocomplete="off" /></label>
  <p v-if="groups.length === 0" class="note">{{ query ? "No port matches this filter." : "No port was found." }}</p>
  <section v-for="g in groups" :key="g.reach" :class="g.reach">
    <h2>{{ g.title }}</h2>
    <p class="note">{{ g.note }}</p>
    <table>
      <thead>
        <tr><th scope="col">Port</th><th scope="col">Used by</th><th scope="col">Address</th></tr>
      </thead>
      <tbody>
        <tr v-for="p in g.ports" :key="`${p.port}${p.protocol}${p.node.id}`">
          <td class="port"><strong>{{ p.port }}</strong> {{ p.protocol }}</td>
          <td><button class="plain" @click="$emit('select', p.node)">{{ shortName(p.node) }}</button></td>
          <td>{{ p.addresses.join(", ") }}</td>
        </tr>
      </tbody>
    </table>
  </section>
</template>

<style scoped>
.filter { display: flex; flex-wrap: wrap; align-items: center; gap: 0.75rem; margin: 1.25rem 0 0; }
input { width: 16rem; max-width: 100%; padding: 0.35rem 0.6rem; border: 1px solid var(--faded); border-radius: 6px; background: var(--sheet); }
section { margin-top: 2rem; }
table { width: 100%; max-width: 60rem; margin-top: 0.75rem; border-collapse: collapse; background: var(--sheet); table-layout: fixed; }
th, td { padding: 0.45rem 0.9rem; text-align: start; vertical-align: baseline; overflow-wrap: anywhere; }
th { font-weight: 400; color: var(--faded); }
tbody tr { border-top: 1px solid #d5e1e7; }
th:first-child { width: 8.5rem; }
.port { font-variant-numeric: tabular-nums; color: var(--faded); }
.port strong { display: inline-block; min-width: 3.7rem; font-size: 1.25rem; color: var(--ink); }
.network h2, .network .port strong { color: var(--marker); }
@media (max-width: 40rem) {
  th, td { padding-inline: 0.5rem; }
  th:first-child { width: 6rem; }
}
</style>
