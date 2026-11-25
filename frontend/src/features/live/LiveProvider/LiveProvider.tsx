import {
  createContext,
  use,
  useEffect,
  useState,
  useSyncExternalStore,
  type ReactNode,
} from "react";
import { LiveFeed, type LiveOptions, type LiveState } from "@/features/live/liveFeed";

const LiveContext = createContext<LiveFeed | undefined>(undefined);

type Props = { options: LiveOptions; children: ReactNode };

// LiveProvider keeps one live connection for everything inside it: the status
// line and the panel share it, so a browser tab opens one WebSocket.
export function LiveProvider({ options, children }: Props) {
  const [feed] = useState(() => new LiveFeed(options));
  useEffect(() => {
    feed.start();
    return () => {
      feed.stop();
    };
  }, [feed]);
  return <LiveContext value={feed}>{children}</LiveContext>;
}

// useLive returns the live state, re-rendering whenever it changes.
export function useLive(): LiveState {
  const feed = useLiveFeed();
  return useSyncExternalStore(feed.subscribe, feed.getState);
}

// useLiveFeed returns the live connection itself, for components that act on
// it (e.g. showing a relay state the card just confirmed).
export function useLiveFeed(): LiveFeed {
  const feed = use(LiveContext);
  if (!feed) {
    throw new Error("useLive must be used inside a LiveProvider");
  }
  return feed;
}
