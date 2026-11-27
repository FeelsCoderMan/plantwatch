#!/bin/sh
# Drive the simulated temperature across Fan control's Band and
# back, so the Event log shows one automatic switch on and one off. Needs the
# stack running. Run through make backend-sweep FROM=25 TO=32 RATE=0.5: FROM
# below the Band, TO above it, RATE in °C per second.
set -eu

: "${SIM_TEMPERATURE:?set by make backend-sweep}"
from=${1:?FROM, a temperature below the Band}
to=${2:?TO, a temperature above the Band}
rate=${3:?RATE, in °C per second}
settle_seconds=3 # a few Polls at each end, so Fan control sees the temperature there
poll_seconds=1   # how often to ask whether a ramp has reached its target

# put sends one setting to the Simulator's temperature drive.
put() {
	curl -sSf -X PUT -H 'Content-Type: application/json' -d "$1" -o /dev/null "$SIM_TEMPERATURE"
}

# ramp_to TARGET: start a ramp at RATE and wait until the Sensor holds TARGET.
ramp_to() {
	echo "ramping to $1 °C at $rate °C/s"
	put "{\"mode\":\"ramp\",\"to\":$1,\"per_second\":$rate}"
	until curl -sSf "$SIM_TEMPERATURE" | grep -q '"mode":"hold"'; do
		sleep "$poll_seconds"
	done
}

# Settle below the Band first: a fan left on turns off here, before the
# sweep, so the sweep itself starts from a known place.
put "{\"mode\":\"hold\",\"value\":$from}"
sleep "$settle_seconds"
echo "settled at $from °C (fan off in Auto); the sweep starts now: expect one on, then one off"
ramp_to "$to"
sleep "$settle_seconds" # above the Band: the fan turns on once
ramp_to "$from"
sleep "$settle_seconds" # and below it: the fan turns off once
put '{"mode":"walk"}'
echo "done: the temperature walks again; see the Events tab for one on and one off"
