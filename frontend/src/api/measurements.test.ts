import { fetchMeasurementHistory } from "@/api/measurements";
import { BackendUnreachableError } from "@/api/errors";

// A history download that starts in time but is cut off by its time limit is
// "too slow", never "data the console can't display".
//
// fetch is stubbed here, not faked with MSW: aborting a download part-way
// through an MSW answer trips an assertion inside jsdom's HTTP client. The
// stub behaves as a browser does: the answer's headers arrive, its body
// stalls, and aborting the request fails the read with the abort's reason.
const TIMEOUT_MS = 50;

function stalledFetch(_input: unknown, init?: RequestInit): Promise<Response> {
  const signal = init?.signal;
  const body = new ReadableStream<Uint8Array>({
    start(controller) {
      controller.enqueue(new TextEncoder().encode('[{"device":"sensor",'));
      signal?.addEventListener("abort", () => {
        controller.error(signal.reason);
      });
    },
  });
  return Promise.resolve(new Response(body, { headers: { "Content-Type": "application/json" } }));
}

describe("fetchMeasurementHistory", () => {
  it("a download cut off by its time limit counts as an unreachable server", async () => {
    vi.stubGlobal("fetch", stalledFetch);
    const to = new Date("2026-11-25T10:42:06Z");
    const from = new Date(to.getTime() - 600_000);

    await expect(fetchMeasurementHistory(from, to, TIMEOUT_MS)).rejects.toBeInstanceOf(
      BackendUnreachableError,
    );
  });
});
