# Faults are injected by a TCP proxy in front of each Device

The Simulator puts a fault-injecting TCP proxy in front of each Device's Modbus server (the server moves to an internal port; the Device's public port is the proxy). Faults are therefore real bytes on the wire: dropped connections, held-back responses, and frames with a broken header. We chose this over injecting faults inside the Modbus handler because a handler can only delay or answer with a well-formed exception, never send a malformed frame, and the backend has to survive malformed responses. Malformed means a broken header (length or function code), not altered data bytes: Modbus TCP has no checksum, so altered data would read as plausible wrong values rather than a detectable fault.

## Consequences

- One proxy per Device port (ADR 0005), so a Fault on one Device never affects another.
- Fault modes are switched through the Simulator's own admin HTTP API, which is a test and demo tool, not product surface.
