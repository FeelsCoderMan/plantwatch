import { ws } from "msw";
import { liveUrl } from "@/api/live";
import { CLOSE_GOING_AWAY, CLOSE_SESSION_EXPIRED } from "@/test/constants";
import { server } from "@/test/server";

// LiveServer drives the backend's WebSocket, faked with MSW.
export type LiveServer = {
  push: (measurements: object[]) => void; // send one batch to every connected console
  pushRaw: (message: string) => void; // send any text, e.g. a malformed message
  pushDeviceStatus: (device: object) => void; // send one Device's new health
  pushRelayStates: (channels: object[]) => void; // send every Channel's state
  pushEvent: (event: object) => void; // send one new Event
  pushFanControl: (settings: object) => void; // send Fan control's saved settings
  pushOnConnect: (measurements: object[]) => void; // send a batch the moment a console next connects
  pushStatusOnConnect: (device: object) => void; // send a Device's health the moment a console next connects
  dropAll: () => void; // close every connection, as a restarting backend would
  expireSessions: () => void; // close every connection as the backend does when a session expires
  refuse: (refusing: boolean) => void; // close new connections at once
  connections: () => number; // how many times a console has connected
};

// serveLive installs the fake WebSocket endpoint; consoles connect normally.
export function serveLive(): LiveServer {
  const link = ws.link(liveUrl().href);
  let refusing = false;
  let onConnect: string | undefined;
  let connected = 0;
  server.use(
    link.addEventListener("connection", ({ client }) => {
      connected++;
      if (refusing) {
        client.close(CLOSE_GOING_AWAY);
        return;
      }
      if (onConnect !== undefined) {
        client.send(onConnect);
        onConnect = undefined;
      }
    }),
  );
  return {
    push: (measurements) => {
      link.broadcast(measurementsMessage(measurements));
    },
    pushRaw: (message) => {
      link.broadcast(message);
    },
    pushDeviceStatus: (device) => {
      link.broadcast(deviceStatusMessage(device));
    },
    pushRelayStates: (channels) => {
      link.broadcast(JSON.stringify({ type: "relay_states", data: channels }));
    },
    pushFanControl: (settings) => {
      link.broadcast(JSON.stringify({ type: "fan_control", data: settings }));
    },
    pushEvent: (event) => {
      link.broadcast(JSON.stringify({ type: "event", data: event }));
    },
    pushOnConnect: (measurements) => {
      onConnect = measurementsMessage(measurements);
    },
    pushStatusOnConnect: (device) => {
      onConnect = deviceStatusMessage(device);
    },
    dropAll: () => {
      for (const client of link.clients) {
        client.close(CLOSE_GOING_AWAY);
      }
    },
    expireSessions: () => {
      for (const client of link.clients) {
        client.close(CLOSE_SESSION_EXPIRED);
      }
    },
    refuse: (on) => {
      refusing = on;
    },
    connections: () => connected,
  };
}

// measurementsMessage is a batch as the backend sends it over the WebSocket.
function measurementsMessage(measurements: object[]): string {
  return JSON.stringify({ type: "measurements", data: measurements });
}

// deviceStatusMessage is one Device's health as the backend pushes it.
function deviceStatusMessage(device: object): string {
  return JSON.stringify({ type: "device_status", data: device });
}
