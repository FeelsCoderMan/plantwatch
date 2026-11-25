#!/bin/sh
# Drive the simulated temperature across Fan control's Band
# (on above 30.0 °C, off below 27.0 °C by default) and back, so the Event log
# shows one automatic switch on and one off. Needs the stack running.
set -eu

: "${SIM_TEMPERATURE:?set by make sweep}"
RATE=0.5 # °C per second: 25 → 32 °C takes 14 s

# ramp_to TARGET RATE: start a ramp and wait until the Sensor holds TARGET.
ramp_to() {
	echo "ramping to $1 °C at $2 °C/s"
	curl -sSf -X PUT -H 'Content-Type: application/json' \
		-d "{\"mode\":\"ramp\",\"to\":$1,\"per_second\":$2}" -o /dev/null "$SIM_TEMPERATURE"
	until curl -sSf "$SIM_TEMPERATURE" | grep -q '"mode":"hold"'; do
		sleep 1
	done
}

# Settle below the Band first: a fan left on turns off here, before the
# sweep, so the sweep itself starts from a known place.
ramp_to 25 2
sleep 3
echo "settled at 25 °C (fan off in Auto); the sweep starts now: expect one on, then one off"
ramp_to 32 "$RATE"
sleep 3        # a few Polls above the Band: the fan turns on once
ramp_to 25 "$RATE"
sleep 3        # and below it: the fan turns off once
curl -sSf -X PUT -H 'Content-Type: application/json' -d '{"mode":"walk"}' -o /dev/null "$SIM_TEMPERATURE"
echo "done: the temperature walks again; see the Events tab for one on and one off"
