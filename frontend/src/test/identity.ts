import { http, HttpResponse } from "msw";
import { server } from "@/test/server";

// A fake of the identity service's users API (/api/users), kept in memory:
// enough of its rules (versions, the lock-out guards, codes) for the Admin
// panel's tests, and a record of every write it was sent. A test that needs
// another answer installs its own handler after this one.

// A user as the API sends one.
export type FakeUser = {
  username: string;
  active: boolean;
  capabilities: string[];
  version: number;
};

// A history entry as the API sends one.
export type FakeEntry = { at: string; kind: string; by: string | null; capability: string | null };

// A write the fake received: method, path, and the JSON body (if any).
export type Sent = { method: string; path: string; body: unknown };

const SEE = [
  ["read:sensor", "See sensor readings"],
  ["read:relay", "See relay states"],
  ["read:thermocouple", "See thermocouple readings"],
  ["read:fan_speed", "See fan speed"],
  ["read:events", "See the event log"],
  ["read:device_status", "See device status"],
] as const;
const CONTROL = [
  ["write:relay", "Switch relays"],
  ["write:fan_speed", "Set fan speed"],
  ["write:thresholds", "Change Fan control settings"],
  ["write:reset", "Reset devices"],
] as const;
const USERS = [
  ["read:users", "See users and their capabilities"],
  ["write:users", "Manage users and their capabilities"],
] as const;

export const ALL_READS = SEE.map(([c]) => c);
export const ALL_CONTROLS = CONTROL.map(([c]) => c);
export const ADMIN_PERMS = [...ALL_READS, ...ALL_CONTROLS, "read:users", "write:users"];

// The catalog, as identity serves it.
export const CATALOG = {
  capabilities: [
    ...SEE.map(([capability, label]) => ({ capability, label, group: "see" })),
    ...CONTROL.map(([capability, label]) => ({ capability, label, group: "control" })),
    ...USERS.map(([capability, label]) => ({ capability, label, group: "users" })),
  ],
  presets: [
    { preset: "viewer", label: "Viewer", capabilities: ALL_READS },
    { preset: "operator", label: "Operator", capabilities: [...ALL_READS, ...ALL_CONTROLS] },
    { preset: "admin", label: "Admin", capabilities: ADMIN_PERMS },
  ],
};

export type FakeIdentity = {
  users: Map<string, FakeUser>;
  history: Map<string, FakeEntry[]>;
  sent: Sent[];
  reads: () => number; // how often the list was asked for
};

// serveIdentity installs the fake, signed in as me, holding users.
export function serveIdentity(me: string, users: FakeUser[]): FakeIdentity {
  const fake: FakeIdentity = {
    users: new Map(users.map((u) => [u.username, { ...u }])),
    history: new Map(),
    sent: [],
    reads: () => listReads,
  };
  let listReads = 0;
  const found = (name: string) => fake.users.get(name);
  const record = async (request: Request, path: string) => {
    const body: unknown = await request.json().catch(() => undefined);
    fake.sent.push({ method: request.method, path, body });
    return body;
  };
  const conflict = (code: string) => HttpResponse.json({ error_code: code }, { status: 409 });

  server.use(
    http.get("/api/users/catalog", () => HttpResponse.json(CATALOG)),
    http.get("/api/users", () => {
      listReads++;
      return HttpResponse.json(sorted(fake.users));
    }),
    http.post("/api/users", async ({ request }) => {
      const body = (await record(request, "/api/users")) as { username: string };
      if (fake.users.has(body.username)) {
        return HttpResponse.json(
          { field: "username", error_code: "username_taken" },
          { status: 400 },
        );
      }
      const user = { username: body.username, active: true, capabilities: [], version: 0 };
      fake.users.set(user.username, user);
      return HttpResponse.json(user, { status: 201 });
    }),
    http.get("/api/users/:name/history", ({ params }) =>
      found(String(params.name))
        ? HttpResponse.json(fake.history.get(String(params.name)) ?? [])
        : new HttpResponse(null, { status: 404 }),
    ),
    http.get("/api/users/:name", ({ params }) => {
      const user = found(String(params.name));
      return user ? HttpResponse.json(user) : new HttpResponse(null, { status: 404 });
    }),
    http.put("/api/users/:name/capabilities", async ({ request, params }) => {
      const name = String(params.name);
      const body = (await record(request, `/api/users/${name}/capabilities`)) as {
        capabilities: string[];
        version: number;
      };
      const user = found(name);
      if (!user) {
        return new HttpResponse(null, { status: 404 });
      }
      if (body.version !== user.version) {
        return conflict("capabilities_changed");
      }
      if (name === me && !body.capabilities.includes("write:users")) {
        return conflict("cannot_change_own_management");
      }
      const changed = !sameSet(body.capabilities, user.capabilities);
      const saved = {
        ...user,
        capabilities: inCatalogOrder(body.capabilities),
        version: changed ? user.version + 1 : user.version,
      };
      fake.users.set(name, saved);
      return HttpResponse.json(saved);
    }),
    http.post("/api/users/:name/password", async ({ request, params }) => {
      await record(request, `/api/users/${String(params.name)}/password`);
      return new HttpResponse(null, { status: 204 });
    }),
    http.post("/api/users/:name/deactivate", async ({ request, params }) => {
      const name = String(params.name);
      await record(request, `/api/users/${name}/deactivate`);
      if (name === me) {
        return conflict("cannot_deactivate_self");
      }
      return activation(fake, name, false);
    }),
    http.post("/api/users/:name/reactivate", async ({ request, params }) => {
      const name = String(params.name);
      await record(request, `/api/users/${name}/reactivate`);
      return activation(fake, name, true);
    }),
  );
  return fake;
}

// user builds a FakeUser: active, at version 1 unless said otherwise.
export function user(
  username: string,
  capabilities: readonly string[],
  { active = true, version = 1 }: { active?: boolean; version?: number } = {},
): FakeUser {
  return { username, active, capabilities: [...capabilities], version };
}

// writes are the writes the fake received, as "METHOD path".
export function writes(fake: FakeIdentity): string[] {
  return fake.sent.map((s) => `${s.method} ${s.path}`);
}

function activation(fake: FakeIdentity, name: string, active: boolean) {
  const found = fake.users.get(name);
  if (!found) {
    return new HttpResponse(null, { status: 404 });
  }
  const changed = { ...found, active };
  fake.users.set(name, changed);
  return HttpResponse.json(changed);
}

const ORDER: readonly string[] = CATALOG.capabilities.map((c) => c.capability);

function inCatalogOrder(capabilities: string[]): string[] {
  return [...capabilities].sort((a, b) => ORDER.indexOf(a) - ORDER.indexOf(b));
}

function sameSet(a: string[], b: string[]): boolean {
  return a.length === b.length && a.every((c) => b.includes(c));
}

function sorted(users: Map<string, FakeUser>): FakeUser[] {
  return [...users.values()].sort((a, b) => a.username.localeCompare(b.username));
}
