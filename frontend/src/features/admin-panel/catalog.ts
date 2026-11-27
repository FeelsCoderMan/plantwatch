import type { Catalog, CapabilityGroup } from "@/api/schema";

// CatalogEntry is one capability as the catalog lists it.
export type CatalogEntry = Catalog["capabilities"][number];

// Group is one of the catalog's groups (See, Control, Users) with its capabilities.
export type Group = { group: CapabilityGroup; entries: CatalogEntry[] };

// groupsOf is the catalog's groups in order, each with its capabilities in order.
export function groupsOf(catalog: Catalog): Group[] {
  const groups: Group[] = [];
  for (const entry of catalog.capabilities) {
    const last = groups.at(-1);
    if (last?.group === entry.group) {
      last.entries.push(entry);
    } else {
      groups.push({ group: entry.group, entries: [entry] });
    }
  }
  return groups;
}

// inCatalogOrder is the capabilities of a set, in the catalog's order.
export function inCatalogOrder(catalog: Catalog, set: ReadonlySet<string>): string[] {
  return catalog.capabilities.map((c) => c.capability).filter((c) => set.has(c));
}
