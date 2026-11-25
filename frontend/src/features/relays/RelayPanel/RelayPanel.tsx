import { useState } from "react";
import { asError } from "@/api/errors";
import { switchMessage } from "@/api/errorMessages";
import type { Channel } from "@/api/schema";
import { switchRelay } from "@/api/relays";
import { RELAY_TEXT } from "@/features/relays/constants";
import { useLive, useLiveFeed } from "@/features/live/LiveProvider/LiveProvider";
import styles from "@/features/relays/RelayPanel/RelayPanel.module.css";

type Props = {
  canSwitch: boolean; // the session holds write:relay
  requestTimeoutMs: number;
};

// RelayPanel shows every relay card Channel's confirmed state and lets an
// operator switch one; without write:relay the tiles show states only. Nothing is optimistic: a tile changes only when the
// card has confirmed the new state.
export function RelayPanel({ canSwitch, requestTimeoutMs }: Props) {
  const { relays } = useLive();
  if (!relays) {
    return null;
  }
  return (
    <section aria-label="Relays" className={styles.panel}>
      <h2 className={styles.heading}>Relays</h2>
      <div className={styles.grid}>
        {relays.map((c) => (
          <ChannelTile
            key={c.number}
            channel={c}
            canSwitch={canSwitch}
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
  requestTimeoutMs: number;
};

function ChannelTile({ channel, canSwitch, requestTimeoutMs }: TileProps) {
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
    >
      <h3 className={styles.label}>{channel.label}</h3>
      <p className={styles.state}>
        <span className={styles.marker} aria-hidden="true" />
        {RELAY_TEXT[stateName(channel)]}
      </p>
      {canSwitch && (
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
