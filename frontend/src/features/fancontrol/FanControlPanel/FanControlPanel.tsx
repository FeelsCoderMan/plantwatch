import { useState, type CSSProperties } from "react";
import type { Band, Channel, FanControl, Measurement } from "@/api/schema";
import { FAN_CONTROL_TEXT, SCALE_MAX, SCALE_MIN } from "@/features/fancontrol/constants";
import { FanControlForm } from "@/features/fancontrol/FanControlForm/FanControlForm";
import { bandSentence, fanSentence, gaugeLabel } from "@/features/fancontrol/describe";
import { FAN_MODE_NAMES } from "@/lib/constants";
import { celsius } from "@/lib/format";
import { formatValue } from "@/lib/format";
import { useLive } from "@/features/live/LiveProvider/LiveProvider";
import type { LiveState } from "@/features/live/liveFeed";
import { isStale } from "@/features/measurements/stale";
import { useNow } from "@/features/measurements/useNow";
import styles from "@/features/fancontrol/FanControlPanel/FanControlPanel.module.css";

type Props = {
  canChange: boolean; // the session holds write:thresholds
  refreshIntervalMs: number;
  requestTimeoutMs: number;
  staleAfterMs: number;
};

// FanControlPanel shows why the fan is in its state: the Band on a gauge,
// with the live temperature against it, the Mode, and the fan's confirmed
// state. Without a fresh temperature it says Fan control is holding. With
// write:thresholds, "Change settings" opens a form in place of the sentence.
export function FanControlPanel({
  canChange,
  refreshIntervalMs,
  requestTimeoutMs,
  staleAfterMs,
}: Props) {
  const live = useLive();
  const now = useNow(refreshIntervalMs);
  const [editing, setEditing] = useState(false);
  const settings = live.fanControl;
  if (!settings) {
    return null;
  }
  const reading = temperatureOf(live.latest);
  const holding = isHolding(live, reading, now, staleAfterMs);
  return (
    <section aria-label={FAN_CONTROL_TEXT.heading} className={styles.panel}>
      <div className={styles.head}>
        <h2 className={styles.heading}>{FAN_CONTROL_TEXT.heading}</h2>
        <span className={styles.mode}>{FAN_MODE_NAMES[settings.mode]}</span>
        {canChange && !editing && (
          <button
            type="button"
            className={styles.change}
            onClick={() => {
              setEditing(true);
            }}
          >
            {FAN_CONTROL_TEXT.change}
          </button>
        )}
      </div>
      {editing ? (
        <FanControlForm
          current={settings}
          requestTimeoutMs={requestTimeoutMs}
          onDone={() => {
            setEditing(false);
          }}
        />
      ) : (
        <p className={styles.sentence}>{bandSentence(settings)}</p>
      )}
      <Gauge band={settings.band} temperature={reading?.value} holding={holding} />
      <p className={styles.fan} data-state={stateName(fanState(live.relays, settings))}>
        <span className={styles.marker} aria-hidden="true" />
        {fanSentence(settings.fan.label, fanState(live.relays, settings))}
      </p>
      {holding && <p className={styles.holding}>{FAN_CONTROL_TEXT.holding}</p>}
    </section>
  );
}

type GaugeProps = {
  band: Band;
  temperature: number | undefined; // the latest known, fresh or not
  holding: boolean;
};

// Gauge draws the scale with the Band shaded, each threshold marked, and a
// needle at the temperature (dashed while holding).
function Gauge({ band, temperature, holding }: GaugeProps) {
  return (
    <div className={styles.gauge} role="img" aria-label={gaugeLabel(band, temperature)}>
      <div className={styles.track}>
        <div
          className={styles.band}
          style={position({ "--from": at(band.lower), "--to": at(band.upper) })}
        />
        {temperature !== undefined && (
          <div
            className={styles.needle}
            data-holding={holding}
            style={position({ "--at": at(temperature) })}
          >
            <span className={styles.reading}>{celsius(temperature)}</span>
          </div>
        )}
      </div>
      <div className={styles.scale}>
        <span className={styles.end}>{SCALE_MIN}</span>
        <span className={styles.lower} style={position({ "--at": at(band.lower) })}>
          {formatValue(band.lower)}
        </span>
        <span className={styles.upper} style={position({ "--at": at(band.upper) })}>
          {formatValue(band.upper)}
        </span>
        <span className={styles.end}>{SCALE_MAX}</span>
      </div>
    </div>
  );
}

// at is t's place on the scale, 0–1, clamped to its ends.
function at(t: number): number {
  return Math.min(1, Math.max(0, (t - SCALE_MIN) / (SCALE_MAX - SCALE_MIN)));
}

// position passes places on the scale to CSS as custom properties.
function position(vars: Record<`--${string}`, number>): CSSProperties {
  return vars;
}

// isHolding reports whether Fan control has no fresh temperature to act on.
// While the console is still learning the values and the Devices' health,
// it doesn't know, so it doesn't say.
function isHolding(
  live: LiveState,
  reading: Measurement | undefined,
  now: Date,
  staleAfterMs: number,
): boolean {
  if (isStillLearning(live)) {
    return false;
  }
  return reading === undefined || isStale(reading, now, staleAfterMs, live.devices);
}

// isStillLearning reports whether the console doesn't yet know the values or
// the Devices' health (the back-fill hasn't answered).
function isStillLearning(live: LiveState): boolean {
  return live.latest === undefined || live.devices === undefined;
}

// temperatureOf is the Sensor's latest temperature, if any.
function temperatureOf(latest: Measurement[] | undefined): Measurement | undefined {
  return latest?.find((m) => m.device === "sensor" && m.quantity === "temperature");
}

// fanState is the fan Channel's confirmed state; undefined/null when unknown.
function fanState(relays: Channel[] | undefined, f: FanControl): boolean | null | undefined {
  return relays?.find((c) => c.number === f.fan.number)?.on;
}

function stateName(on: boolean | null | undefined): string {
  if (on === null || on === undefined) {
    return "unknown";
  }
  return on ? "on" : "off";
}
