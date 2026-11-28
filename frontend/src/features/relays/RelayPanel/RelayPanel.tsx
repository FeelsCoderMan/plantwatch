import { useState } from "react";
import { asError } from "@/api/errors";
import { switchMessage } from "@/api/errorMessages";
import type { Channel, FanControl } from "@/api/schema";
import { switchRelay } from "@/api/relays";
import { StateBadge } from "@/components/StateBadge/StateBadge";
import { StateLegend } from "@/components/StateLegend/StateLegend";
import { RELAY_LEGEND_TEXT, RELAY_STATES, RELAY_TEXT } from "@/features/relays/constants";
import { useLive, useLiveFeed } from "@/live/LiveProvider/LiveProvider";
import styles from "@/features/relays/RelayPanel/RelayPanel.module.css";

type Props = {
  canSwitch: boolean; // the session holds write:relay
  requestTimeoutMs: number;
};

// RelayPanel shows every relay card Channel's confirmed state and lets an
// operator switch one; without write:relay the tiles show states only, and
// the Channel Fan control drives in Auto says "Auto" instead. Nothing is
// optimistic: a tile changes only when the card has confirmed the new state.
export function RelayPanel({ canSwitch, requestTimeoutMs }: Props) {
  const { relays, fanControls } = useLive();
  if (!relays) {
    return null;
  }
  return (
    <section aria-label="Relays" className={styles.panel}>
      <div className={styles.head}>
        <h2 className={styles.heading}>Relays</h2>
        <StateLegend
          name={RELAY_LEGEND_TEXT.name}
          title={RELAY_LEGEND_TEXT.title}
          entries={Object.values(RELAY_STATES)}
        />
      </div>
      <div className={styles.grid}>
        {relays.map((c) => (
          <ChannelTile
            key={c.number}
            channel={c}
            canSwitch={canSwitch}
            auto={isAutoControlled(fanControls, c)}
            requestTimeoutMs={requestTimeoutMs}
          />
        ))}
      </div>
    </section>
  );
}

type TileProps = {
  channel: Channel;
  canSwitch: boolean;
  auto: boolean; // Fan control drives this Channel now
  requestTimeoutMs: number;
};

function ChannelTile({ channel, canSwitch, auto, requestTimeoutMs }: TileProps) {
  const feed = useLiveFeed();
  const [pending, setPending] = useState(false);
  const [failure, setFailure] = useState<string | undefined>(undefined);
  const known = isKnown(channel);

  async function toggle() {
    setPending(true);
    setFailure(undefined);
    try {
      feed.confirmChannel(await switchRelay(channel.number, !channel.on, requestTimeoutMs));
    } catch (error) {
      setFailure(switchMessage(asError(error)));
    } finally {
      setPending(false);
    }
  }

  return (
    <div
      role="group"
      aria-label={channel.label}
      className={styles.tile}
      data-state={stateName(channel)}
      data-auto={auto || undefined}
    >
      <h3 className={styles.label}>{channel.label}</h3>
      <p className={styles.state}>
        <StateBadge state={RELAY_STATES[stateName(channel)]} />
        {auto && <StateBadge state={RELAY_STATES.auto} />}
      </p>
      {auto && <p className={styles.auto}>{RELAY_TEXT.autoNote}</p>}
      {canSwitch && !auto && (
        <button
          type="button"
          className={styles.button}
          disabled={!known || pending}
          onClick={() => void toggle()}
        >
          {buttonText(channel, pending)}
        </button>
      )}
      {failure && (
        <p role="alert" className={styles.failure}>
          {failure}
        </p>
      )}
    </div>
  );
}

// isAutoControlled reports whether Fan control drives c now: some rule in
// Auto drives it.
function isAutoControlled(rules: FanControl[] | undefined, c: Channel): boolean {
  return (rules ?? []).some((r) => drivesInAuto(r, c));
}

// drivesInAuto reports whether rule is in Auto and drives c.
function drivesInAuto(rule: FanControl, c: Channel): boolean {
  return rule.mode === "auto" && rule.fans.some((f) => f.number === c.number);
}

// stateName names a Channel's state for text and styling.
function stateName(channel: Channel): "on" | "off" | "unknown" {
  if (channel.on === null) {
    return "unknown";
  }
  return channel.on ? "on" : "off";
}

// isKnown reports whether the card's state for the Channel is known.
function isKnown(channel: Channel): boolean {
  return channel.on !== null;
}

// buttonText says what pressing the button will do.
function buttonText(channel: Channel, pending: boolean): string {
  if (pending) {
    return RELAY_TEXT.switching;
  }
  return channel.on === true ? RELAY_TEXT.turnOff : RELAY_TEXT.turnOn;
}
