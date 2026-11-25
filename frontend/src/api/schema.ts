import { z } from "zod";

// The backend's JSON for one Measurement, checked on arrival and turned into
// the typed Measurement the UI uses. Anything else is rejected here, so no
// component ever renders a half-formed value.
const measurementJson = z
  .object({
    device: z.string().min(1),
    quantity: z.string().min(1),
    value: z.number(),
    unit: z.string(),
    measured_at: z.iso.datetime({ offset: true }),
  })
  .transform((m) => ({
    device: m.device,
    quantity: m.quantity,
    value: m.value,
    unit: m.unit,
    measuredAt: new Date(m.measured_at),
  }));

export const latestMeasurementsJson = z.array(measurementJson);

// The error codes an error answer may carry (rule 8): one object, or an array
// of them. Only the codes are kept; any other text in the body is ignored.
const problemJson = z.object({ error_code: z.string() });
export const errorCodesJson = z
  .union([problemJson, z.array(problemJson)])
  .transform((body) => (Array.isArray(body) ? body : [body]).map((p) => p.error_code));

// One message on the live WebSocket: `type` says what `data` holds. Types
// other than "measurements" are reserved for later (device status, events).
export const liveMessageJson = z.object({ type: z.string(), data: z.unknown() });

// Measurement is one timestamped value of one Quantity reported by one Device.
export type Measurement = z.output<typeof measurementJson>;
