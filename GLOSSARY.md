# Plantwatch

The words Plantwatch uses for its simulated plant, the devices in it, and the people allowed to watch and control them.

## Language

### Field

**Device**:
One simulated field instrument, reachable at its own Modbus address.
_Avoid_: slave, node, unit

**Sensor**:
The Device that measures ambient temperature and relative humidity.
_Avoid_: probe, environment module

**Simulator**:
The separate process that hosts the Devices and answers for them over the network.
_Avoid_: mock, fake, emulator

**Register map**:
The documented table of which Modbus register holds which quantity, and how that quantity is scaled.
_Avoid_: memory map, layout

**Relay card**:
The Device with eight switchable outputs, each of which can be turned on or off from the console.
_Avoid_: relay board, IO module, coil bank

**Channel**:
One of a Relay card's outputs, known by its configured label (such as "Fan 1").
_Avoid_: relay, port, output, coil

**Quantity**:
What a Measurement measures, such as temperature or humidity, as distinct from its value.
_Avoid_: metric, channel, field

**Measurement**:
One timestamped value of one Quantity reported by one Device.
_Avoid_: reading, sample, datapoint

**Stale**:
Said of a Measurement that can't be trusted to describe its Device's current state: it is too old, or its Device isn't Online.
_Avoid_: old, expired, outdated

**Trend**:
A Quantity's Measurements over a recent window of time, drawn as a line so an operator can see where it is heading.
_Avoid_: graph, chart, sparkline, history

**Poll**:
One request from the backend to a Device for its current values; a successful Poll yields one batch of Measurements sharing a timestamp.
_Avoid_: scan, fetch, read cycle

### Device health

**Device status**:
How a Device is answering the backend right now: Unknown, Online, Degraded or Offline.
_Avoid_: state, health, connectivity

**Unknown**:
The Device status before the backend has finished its first Poll of that Device.
_Avoid_: pending, initialising

**Online**:
The Device status after a successful Poll.
_Avoid_: up, healthy, connected

**Degraded**:
The Device status after a failed Poll, until it either succeeds again or fails often enough to be Offline.
_Avoid_: warning, flaky, partial

**Offline**:
The Device status after several Polls in a row have failed.
_Avoid_: down, dead, disconnected

**Last seen**:
When a Device last answered a Poll successfully.
_Avoid_: last contact, heartbeat

**Fault**:
A deliberately injected failure in how the Simulator answers for one Device (dropped connections, delayed or malformed responses), used to test the backend's behaviour.
_Avoid_: error, chaos, failure mode

### Access

**User**:
A person who signs in to the platform.
_Avoid_: account, login, principal

**Capability**:
Permission to see or do one specific thing, such as reading the Sensor or switching a relay; a User may do exactly what their Capabilities allow.
_Avoid_: permission, right, scope, privilege

**Capability Grant**:
One Capability given to one User by an admin, until revoked; revoking ends it but keeps it, so the grants are the record of who could do what, and who decided.
_Avoid_: assignment, permission row

**Preset**:
A named set of Capabilities granted together as a shortcut, such as Viewer (see everything), Operator (see and control everything) or Admin (an Operator who also manages Users); only the grants it creates count afterwards.
_Avoid_: role, group, profile, level

**Admin panel**:
The console's tab for seeing Users and what each may do, and, for those who may manage Users, creating them, changing their Capability Grants, resetting passwords and deactivating them.
_Avoid_: users tab, user management, settings

**Identity service**:
The separate service that keeps Users and their Capability Grants and signs the tokens that say who a User is and what they may do; it knows nothing about Devices.
_Avoid_: auth server, user service, SSO

**Session**:
The period from a User signing in until they sign out or it ends (eight hours after sign-in, or when a Refresh is refused).
_Avoid_: login, connection

**Refresh**:
Exchanging a Session's long-lived proof for a new short-lived one, which reads the User's Capability Grants again; how a revoked Capability takes effect without signing in again.
_Avoid_: renew token, re-login

### Audit

**Event**:
A recorded happening worth auditing: a control action, a control action that failed, or a change in a Device's status.
_Avoid_: log entry, audit record, notification

**Actor**:
Who caused an Event: a User, or the system itself.
_Avoid_: author, source, initiator

### Control

**Fan control**:
Switching relay Channels from the Sensor's temperature by its rules: each rule turns its Channels on above its Band's upper threshold, off below its lower one, and leaves them unchanged in between.
_Avoid_: thermostat, auto-fan, rules engine

**Fan control rule**:
One hysteresis rule of Fan control: an id and the Channels it drives, set in configuration (ADR 0014), with its own Mode and Band, changed at runtime. Rules and Channels are n-to-n; two rules sharing a Channel must not **conflict** (some temperature making one say on and the other off).
_Avoid_: zone, loop, automation

**Band**:
The temperature range between a Fan control rule's lower and upper thresholds, inside which the rule never switches its Channels.
_Avoid_: deadband, window, range

**Mode**:
Whether a Fan control rule drives its Channels (**Auto**) or only people do (**Manual**).
_Avoid_: state, setting
