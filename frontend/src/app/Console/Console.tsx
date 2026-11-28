import { useCallback, useState } from "react";
import {
  CONSOLE_TABS,
  DASHBOARD_TEXT,
  SECTION_NEEDS,
  TAB_NEEDS,
  type ConsoleTab,
} from "@/app/constants";
import type { SessionControls } from "@/app/SessionGate/SessionGate";
import { Shell } from "@/app/Shell/Shell";
import { StatusLine } from "@/app/StatusLine/StatusLine";
import { GrafanaLink } from "@/app/GrafanaLink/GrafanaLink";
import { TabPanel, Tabs } from "@/app/Tabs/Tabs";
import { can } from "@/api/session";
import type { Session } from "@/api/schema";
import { DeviceStrip } from "@/features/devices/DeviceStrip/DeviceStrip";
import { Confirm } from "@/components/Confirm/Confirm";
import { AdminPanel } from "@/features/admin-panel/AdminPanel/AdminPanel";
import { ADMIN_TEXT } from "@/features/admin-panel/constants";
import { discardQuestion } from "@/features/admin-panel/describe";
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
// the header (Sign out beside the theme switch), then the tabs: the Dashboard
// (opened on sign-in: Devices, instruments, relays, each only for a session
// that may read it, or one line when it may read none) and, for a session
// that may read them, Events and the Admin panel, each fetched only when opened.
// Leaving the Admin panel with unsaved changes asks first. One live
// connection feeds the Dashboard and Events, and ends the session when the
// backend refuses it.
export function Console({
  controls,
  live,
  refreshIntervalMs,
  pollSuccessRefreshMs,
  staleAfterMs,
}: Props) {
  const [chosenTab, setTab] = useState<ConsoleTab>("dashboard");
  const [unsaved, setUnsaved] = useState(0); // the Admin panel's unsaved changes
  const [leavingFor, setLeavingFor] = useState<ConsoleTab>(); // a tab waiting on the discard question
  const tabs = CONSOLE_TABS.filter((t) => mayOpen(t.id, controls.session));
  // A tab the session can no longer open (a refresh took its Capability) shows the Dashboard.
  const tab = mayOpen(chosenTab, controls.session) ? chosenTab : "dashboard";
  const shows = sectionsShown(controls.session);
  const onUnsavedChange = useCallback((count: number) => {
    setUnsaved(count);
  }, []);

  // select opens a tab; leaving unsaved Admin panel changes asks first.
  function select(next: ConsoleTab) {
    if (isLeavingUnsaved(tab, next, unsaved)) {
      setLeavingFor(next);
      return;
    }
    setTab(next);
  }
  return (
    <LiveProvider
      options={{ ...live, onSessionEnded: controls.sessionEnded }}
      capabilities={controls.session.capabilities}
    >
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
        <Tabs label="Console" tabs={tabs} selected={tab} onSelect={select} />
        <TabPanel id="dashboard" selected={tab === "dashboard"}>
          {shows.devices && (
            <DeviceStrip
              requestTimeoutMs={live.requestTimeoutMs}
              pollSuccessRefreshMs={pollSuccessRefreshMs}
            />
          )}
          {shows.measurements && (
            <MeasurementsPanel refreshIntervalMs={refreshIntervalMs} staleAfterMs={staleAfterMs} />
          )}
          {shows.fanControl && (
            <FanControlPanel
              canChange={can(controls.session, "write:thresholds")}
              refreshIntervalMs={refreshIntervalMs}
              requestTimeoutMs={live.requestTimeoutMs}
              staleAfterMs={staleAfterMs}
            />
          )}
          {shows.relays && (
            <RelayPanel
              canSwitch={can(controls.session, "write:relay")}
              requestTimeoutMs={live.requestTimeoutMs}
            />
          )}
          {showsNothing(shows) && <p className={styles.note}>{DASHBOARD_TEXT.nothingShared}</p>}
        </TabPanel>
        {tabs.some((t) => t.id === "events") && (
          <TabPanel id="events" selected={tab === "events"}>
            <EventLog />
          </TabPanel>
        )}
        {tabs.some((t) => t.id === "admin") && (
          <TabPanel id="admin" selected={tab === "admin"}>
            <AdminPanel
              me={controls.session.username}
              canEdit={can(controls.session, "write:users")}
              requestTimeoutMs={live.requestTimeoutMs}
              onUnsavedChange={onUnsavedChange}
            />
          </TabPanel>
        )}
        {leavingFor && (
          <Confirm
            title={discardQuestion(unsaved)}
            confirm={ADMIN_TEXT.discard}
            cancel={ADMIN_TEXT.keepEditing}
            onConfirm={() => {
              setUnsaved(0);
              setTab(leavingFor);
              setLeavingFor(undefined);
            }}
            onCancel={() => {
              setLeavingFor(undefined);
            }}
          />
        )}
      </Shell>
    </LiveProvider>
  );
}

// isLeavingUnsaved reports whether moving to next leaves Admin panel changes unsaved.
function isLeavingUnsaved(tab: ConsoleTab, next: ConsoleTab, unsaved: number): boolean {
  return tab === "admin" && next !== "admin" && unsaved > 0;
}

// Section names one of the Dashboard's sections.
type Section = keyof typeof SECTION_NEEDS;

// sectionsShown says, for each Dashboard section in SECTION_NEEDS, whether
// the session may read it (a new section is one entry there).
function sectionsShown(session: Session): Record<Section, boolean> {
  const entries = Object.entries(SECTION_NEEDS).map(([section, need]) => [
    section,
    can(session, need),
  ]);
  return Object.fromEntries(entries) as Record<Section, boolean>; // one entry per key of SECTION_NEEDS
}

// showsNothing reports whether the session may read none of the Dashboard's sections.
function showsNothing(shows: Record<Section, boolean>): boolean {
  return !Object.values(shows).some(Boolean);
}

// mayOpen reports whether the session may open a tab: the Dashboard always;
// the others need what TAB_NEEDS says.
function mayOpen(tab: ConsoleTab, session: Session): boolean {
  return tab === "dashboard" || can(session, TAB_NEEDS[tab]);
}
