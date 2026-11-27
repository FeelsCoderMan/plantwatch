# One Modbus TCP port per Device

The Simulator is one process, but each Device it hosts listens on its own TCP port (the Sensor on 5020, later the relay card on 5021, and so on), like real instruments on separate network addresses. The alternative was one port with disjoint register ranges. We chose separate ports because fault injection works per connection: on a shared port, "drop the connection" would take every Device offline at once. That would make it impossible to fault just the Sensor without the relay card's status going offline too. One port per Device keeps faults, and therefore each Device's reported status, independent.

## Consequences

- Each Device is configured and polled separately by the backend, with its own connection and status.
- Each Device also has a configured Modbus unit ID, shared by the Simulator and the backend through `.env`. The Simulator rejects requests for any other unit ID.
