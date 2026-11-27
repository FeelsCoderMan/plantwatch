# Polling never waits for storage

Pollers hand each Poll's batch of Measurements to the recorder over a bounded Go channel (64 batches). When the channel is full because the database is slow, the poller **drops that batch** and logs one `measurements_dropped` warning instead of blocking. We chose dropping over blocking because a blocked poller polls late, and what's on screen must track the Simulators within seconds. A late poll would also make a healthy Device look degraded because of a database problem. Losing data is visible (a warning now, a metric later); a stalled poller isn't.

## Consequences

- `main` creates the channel and closes it after every poller has stopped. The recorder drains the remainder with a fresh 5 s deadline, so a clean shutdown doesn't lose the last batches.
- The WebSocket hub is fed from the same path without touching the pollers.
