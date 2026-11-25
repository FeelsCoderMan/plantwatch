import { LIVE_PATH, LIVE_TYPE_MEASUREMENTS } from "@/constants";
import { UnreadableAnswerError } from "@/api/errors";
import { latestMeasurementsJson, liveMessageJson, type Measurement } from "@/api/schema";

// liveUrl is the live WebSocket's address: same origin as the page, ws or wss to match.
export function liveUrl(): URL {
  const url = new URL(LIVE_PATH, window.location.origin);
  url.protocol = isSecurePage(url) ? "wss:" : "ws:";
  return url;
}

// readPushedMeasurements validates one live message. It returns the batch of
// Measurements it carries, or undefined for a message type this console
// doesn't use yet. A malformed message is an UnreadableAnswerError.
export function readPushedMeasurements(raw: unknown): Measurement[] | undefined {
  const message = liveMessageJson.safeParse(parseJson(raw));
  if (!message.success) {
    throw new UnreadableAnswerError({ cause: message.error });
  }
  if (message.data.type !== LIVE_TYPE_MEASUREMENTS) {
    return undefined;
  }
  const batch = latestMeasurementsJson.safeParse(message.data.data);
  if (!batch.success) {
    throw new UnreadableAnswerError({ cause: batch.error });
  }
  return batch.data;
}

function isSecurePage(url: URL): boolean {
  return url.protocol === "https:";
}

// parseJson reads a text frame; anything else (binary, bad JSON) is unreadable.
function parseJson(raw: unknown): unknown {
  if (typeof raw !== "string") {
    throw new UnreadableAnswerError();
  }
  try {
    return JSON.parse(raw);
  } catch (cause) {
    throw new UnreadableAnswerError({ cause });
  }
}
