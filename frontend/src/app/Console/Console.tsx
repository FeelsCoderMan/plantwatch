import type { SessionControls } from "@/app/SessionGate/SessionGate";
import { Shell } from "@/app/Shell/Shell";
import { StatusLine } from "@/app/StatusLine/StatusLine";
import { can } from "@/api/session";
import { DeviceStrip } from "@/features/devices/DeviceStrip/DeviceStrip";
import { EventLog } from "@/features/events/EventLog/EventLog";
import { RelayPanel } from "@/features/relays/RelayPanel/RelayPanel";
import { LiveProvider } from "@/features/live/LiveProvider/LiveProvider";
import type { LiveOptions } from "@/features/live/liveFeed";
import { MeasurementsPanel } from "@/features/measurements/MeasurementsPanel/MeasurementsPanel";
import { SignedInAs } from "@/features/session/SignedInAs/SignedInAs";

type Props = {
  controls: SessionControls;
  live: LiveOptions;
  refreshIntervalMs: number;
  staleAfterMs: number;
};

// Console is the signed-in screen: who is signed in and the connection's
// status in the header, then the Devices and their instruments, all fed by
// one live connection that ends the session when the backend refuses it.
export function Console({ controls, live, refreshIntervalMs, staleAfterMs }: Props) {
  return (
    <LiveProvider options={{ ...live, onSessionEnded: controls.sessionEnded }}>
      <Shell
        status={
          <>
            <SignedInAs username={controls.session.username} onSignOut={controls.signOut} />
            <StatusLine />
          </>
        }
      >
        <DeviceStrip />
        <MeasurementsPanel refreshIntervalMs={refreshIntervalMs} staleAfterMs={staleAfterMs} />
        <RelayPanel
          canSwitch={can(controls.session, "write:relay")}
          requestTimeoutMs={live.requestTimeoutMs}
        />
        <EventLog />
      </Shell>
    </LiveProvider>
  );
}
