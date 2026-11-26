import { useState } from "react";
import { CONSOLE_TABS, type ConsoleTab } from "@/app/constants";
import type { SessionControls } from "@/app/SessionGate/SessionGate";
import { Shell } from "@/app/Shell/Shell";
import { StatusLine } from "@/app/StatusLine/StatusLine";
import { GrafanaLink } from "@/app/GrafanaLink/GrafanaLink";
import { TabPanel, Tabs } from "@/app/Tabs/Tabs";
import { can } from "@/api/session";
import type { Session } from "@/api/schema";
import { DeviceStrip } from "@/features/devices/DeviceStrip/DeviceStrip";
import { EventLog } from "@/features/events/EventLog/EventLog";
import { FanControlPanel } from "@/features/fan-control/FanControlPanel/FanControlPanel";
import { RelayPanel } from "@/features/relays/RelayPanel/RelayPanel";
import { LiveProvider } from "@/live/LiveProvider/LiveProvider";
import type { LiveOptions } from "@/live/liveFeed";
import { MeasurementsPanel } from "@/features/measurements/MeasurementsPanel/MeasurementsPanel";
import styles from "@/app/Console/Console.module.css";
import { Welcome } from "@/features/session/Welcome/Welcome";

type Props = {
  controls: SessionControls;
  live: LiveOptions;
  refreshIntervalMs: number;
  pollSuccessRefreshMs: number;
  staleAfterMs: number;
};

// Console is the signed-in screen: a welcome and the connection's status in
// the header (Sign out beside the theme switch), then two tabs: the Dashboard (Devices, instruments,
// relays; opened on sign-in) and, for a session that may read them, Events,
// fetched only when the tab is opened. One live connection feeds both and
// ends the session when the backend refuses it.
export function Console({
  controls,
  live,
  refreshIntervalMs,
  pollSuccessRefreshMs,
  staleAfterMs,
}: Props) {
  const [tab, setTab] = useState<ConsoleTab>("dashboard");
  const tabs = CONSOLE_TABS.filter((t) => mayOpen(t.id, controls.session));
  return (
    <LiveProvider options={{ ...live, onSessionEnded: controls.sessionEnded }}>
      <Shell
        status={
          <>
            <Welcome username={controls.session.username} onSignOut={controls.signOut} />
            <div className={styles.statusRow}>
              <StatusLine />
              <GrafanaLink />
            </div>
          </>
        }
      >
        <Tabs label="Console" tabs={tabs} selected={tab} onSelect={setTab} />
        <TabPanel id="dashboard" selected={tab === "dashboard"}>
          <DeviceStrip
            requestTimeoutMs={live.requestTimeoutMs}
            pollSuccessRefreshMs={pollSuccessRefreshMs}
          />
          <MeasurementsPanel refreshIntervalMs={refreshIntervalMs} staleAfterMs={staleAfterMs} />
          <FanControlPanel
            canChange={can(controls.session, "write:thresholds")}
            refreshIntervalMs={refreshIntervalMs}
            requestTimeoutMs={live.requestTimeoutMs}
            staleAfterMs={staleAfterMs}
          />
          <RelayPanel
            canSwitch={can(controls.session, "write:relay")}
            requestTimeoutMs={live.requestTimeoutMs}
          />
        </TabPanel>
        {tabs.some((t) => t.id === "events") && (
          <TabPanel id="events" selected={tab === "events"}>
            <EventLog />
          </TabPanel>
        )}
      </Shell>
    </LiveProvider>
  );
}

// mayOpen reports whether the session may open a tab: Events needs read:events.
function mayOpen(tab: ConsoleTab, session: Session): boolean {
  return tab !== "events" || can(session, "read:events");
}
