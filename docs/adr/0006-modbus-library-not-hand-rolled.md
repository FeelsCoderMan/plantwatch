# Use a Modbus library rather than implementing the protocol

The Simulator's Modbus server and the backend's Modbus client both use `github.com/simonvetter/modbus`. Implementing and hardening the protocol ourselves wasn't worth the time it would take from the rest of the platform. A hand-written server and client is roughly 3–4 hours including tests, and the costly part is making the client robust against the malformed frames fault injection deliberately sends. What matters here is correct protocol behaviour, not owning the implementation. Using one library on both sides also means encoding and edge cases behave identically, and it supports RTU (serial), a possible extension. Raw protocol work still happens where it adds value: the fault proxy manipulates Modbus frames at the byte level.

## Consequences

- The README lists this under assumptions, with the estimate above.
- The library logs through the standard `*log.Logger`; the Simulator hands it an adapter into the project logger, so no output bypasses it.
- Found while building the poller: the library's client connects with a hard-coded 5 s timeout (DNS + dial) and takes no context, so one reconnect to a missing Device blocked its poller for ~5 s. The poller now resolves and test-connects to the Device itself, bounded by `MODBUS_REQUEST_TIMEOUT` and the context, and only then lets the library connect to the address that answered. The 5 s window remains only if a Device vanishes between that check and the library's connect.
