# Fan control rules come from configuration; only their settings change at runtime

_Amended: for now configuration allows one rule (README: Fan control, "To extend: several rules", says the limit and how to raise it). Everything below is built and stays._

A Fan control rule's wiring (its id and the relay Channels it drives) is read from `FAN_CONTROL_RULES` at start-up, like every other setting (ADR 0003). Its Mode and Band are runtime settings: changed from the console with `write:thresholds`, saved in Postgres per `rule_id`, applied at once. Nobody creates or deletes rules from the console.

Rules and Channels are n-to-n: a rule may drive several Channels, and a Channel may carry several rules. Two rules sharing a Channel must not conflict, meaning no temperature makes one say on and the other off. Because Bands change at runtime, the check runs at start-up (after loading saved Bands) and on every save, as well as config's structural checks.

Which relay drives which fan is decided by the cabinet's wiring, which an installer changes, not an operator. Operators adjust setpoints and switch Auto/Manual. Keeping wiring in configuration keeps the console to operating work, needs no new capability in the identity service, and means a rule can't point at the wrong Channel by mistake.

## Considered Options

- **Rules seeded into Postgres, client picks**: moves the same static facts from the environment into a table and a seed, without letting anyone do more. Pays off only if wiring had to change without a redeploy.
- **Operators create and delete rules**: needs a new capability, start/stop of controllers at runtime, deciding what happens to a relay when its rule goes, and validation against miswiring (e.g. a cooling Band on the heater). Right for a product sold to sites with no engineer at hand, and even then an engineer-level capability.

## Consequences

- Renaming a rule's id in `FAN_CONTROL_RULES` leaves its saved settings behind: the rule starts from the defaults. A row for a rule no longer configured is ignored; its history stays in the Event log.
- Adding a rule is a configuration change and a restart.
