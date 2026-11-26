import { describe, expect, it } from "vitest";
import { readLiveMessage } from "@/api/live";

// Reading live messages: a type this console uses becomes its message; one
// it doesn't use yet is skipped, never an error.
describe("readLiveMessage", () => {
  it.each([
    {
      name: "a message type this console uses is read",
      raw: '{"type":"relay_states","data":[{"channel":1,"label":"Fan 1","on":true}]}',
      want: { type: "relay_states", channels: [{ number: 1, label: "Fan 1", on: true }] },
    },
    {
      name: "a message type this console doesn't use is skipped",
      raw: '{"type":"thermocouple","data":[]}',
      want: undefined,
    },
  ])("$name", ({ raw, want }) => {
    expect(readLiveMessage(raw)).toEqual(want);
  });
});
