import { useState, type CSSProperties } from "react";
import type { Band, Channel, FanControl, Measurement } from "@/api/schema";
import { Dialog } from "@/components/Dialog/Dialog";
import { StateBadge } from "@/components/StateBadge/StateBadge";
import { StateLegend } from "@/components/StateLegend/StateLegend";
import {
  FAN_CONTROL_TEXT,
  FAN_STATE_LOOKS,
  MODE_LEGEND_TEXT,
  modeStates,
  SCALE_MAX,
  SCALE_MIN,
} from "@/features/fan-control/constants";
import { FanControlForm } from "@/features/fan-control/FanControlForm/FanControlForm";
import { bandSentence, fanSentence, gaugeLabel, primaryFan } from "@/features/fan-control/describe";
import { celsius } from "@/lib/format";
import { formatValue } from "@/lib/format";
import { useLive } from "@/live/LiveProvider/LiveProvider";
import type { LiveState } from "@/live/liveFeed";
import { isStale } from "@/live/stale";
import { useNow } from "@/hooks/useNow";
import styles from "@/features/fan-control/FanControlPanel/FanControlPanel.module.css";

type Props = {
  canChange: boolean; // the session holds write:thresholds
  refreshIntervalMs: number;
  requestTimeoutMs: number;
  staleAfterMs: number;
};

// FanControlPanel shows every Fan control rule, in configured order, one
// panel each (a console design for several rules is still to come).
export function FanControlPanel(props: Props) {
  const { fanControls } = useLive();
  return (
    <>
      {fanControls?.map((settings) => (
        <RulePanel key={settings.rule} settings={settings} {...props} />
      ))}
    </>
  );
}

type RulePanelProps = Props & { settings: FanControl };

// RulePanel shows why a rule's fan is in its state: the Band on a gauge,
// with the live temperature against it, the Mode, and the fan's confirmed
// state. Without a fresh temperature it says Fan control is holding. With
// write:thresholds, "Change settings" opens the settings in a dialog.
function RulePanel({
  settings,
  canChange,
  refreshIntervalMs,
  requestTimeoutMs,
  staleAfterMs,
}: RulePanelProps) {
  const live = useLive();
  const now = useNow(refreshIntervalMs);
  const [editing, setEditing] = useState(false);
  const fanLabel = primaryFan(settings).label;
  const reading = temperatureOf(live.latest);
  const holding = isHolding(live, reading, now, staleAfterMs);
  const modes = modeStates(fanLabel);
  const fanOn = fanState(live.relays, settings);
  const fan = stateName(fanOn);
  return (
    <section aria-label={FAN_CONTROL_TEXT.heading} className={styles.panel}>
      <div className={styles.head}>
        <h2 className={styles.heading}>{FAN_CONTROL_TEXT.heading}</h2>
        <StateBadge state={modes[settings.mode]} />
        {holding && <StateBadge state={modes.holding} />}
        <StateLegend
          name={MODE_LEGEND_TEXT.name}
          title={MODE_LEGEND_TEXT.title}
          entries={Object.values(modes)}
        />
        {canChange && (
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
      <p className={styles.sentence}>{bandSentence(settings)}</p>
      {editing && (
        <Dialog
          title={FAN_CONTROL_TEXT.dialogTitle}
          narrow
          onClose={() => {
            setEditing(false);
          }}
        >
          <FanControlForm
            current={settings}
            requestTimeoutMs={requestTimeoutMs}
            onDone={() => {
              setEditing(false);
            }}
          />
        </Dialog>
      )}
      <Gauge band={settings.band} temperature={reading?.value} holding={holding} />
      <p className={styles.fan} data-state={fan}>
        <StateBadge state={{ ...FAN_STATE_LOOKS[fan], label: fanSentence(fanLabel, fanOn) }} />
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

// fanState is the rule's fan Channel's confirmed state; undefined/null when unknown.
function fanState(relays: Channel[] | undefined, f: FanControl): boolean | null | undefined {
  const fan = primaryFan(f);
  return relays?.find((c) => c.number === fan.number)?.on;
}

// stateName names the fan's state for its look and styling.
function stateName(on: boolean | null | undefined): "on" | "off" | "unknown" {
  if (on === null || on === undefined) {
    return "unknown";
  }
  return on ? "on" : "off";
}
