import { ws } from "msw";
import { liveUrl } from "@/api/live";
import { CLOSE_GOING_AWAY } from "@/test/constants";
import { server } from "@/test/server";

// LiveServer drives the backend's WebSocket, faked with MSW.
export type LiveServer = {
  push: (measurements: object[]) => void; // send one batch to every connected console
  pushRaw: (message: string) => void; // send any text, e.g. a malformed message
  pushOnConnect: (measurements: object[]) => void; // send a batch the moment a console next connects
  dropAll: () => void; // close every connection, as a restarting backend would
  refuse: (refusing: boolean) => void; // close new connections at once
};

// serveLive installs the fake WebSocket endpoint; consoles connect normally.
export function serveLive(): LiveServer {
  const link = ws.link(liveUrl().href);
  let refusing = false;
  let onConnect: string | undefined;
  server.use(
    link.addEventListener("connection", ({ client }) => {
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
    pushOnConnect: (measurements) => {
      onConnect = measurementsMessage(measurements);
    },
    dropAll: () => {
      for (const client of link.clients) {
        client.close(CLOSE_GOING_AWAY);
      }
    },
    refuse: (on) => {
      refusing = on;
    },
  };
}

// measurementsMessage is a batch as the backend sends it over the WebSocket.
function measurementsMessage(measurements: object[]): string {
  return JSON.stringify({ type: "measurements", data: measurements });
}
