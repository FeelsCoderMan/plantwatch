import { GRAFANA_DASHBOARD_PATH } from "@/constants";
import { GRAFANA_LINK_TEXT } from "@/app/constants";
import styles from "@/app/GrafanaLink/GrafanaLink.module.css";

// GrafanaLink opens the Plant overview dashboard (Grafana) in a new tab; a
// build without a Grafana address (e.g. npm run dev) shows no link.
export function GrafanaLink() {
  const grafana = import.meta.env.VITE_GRAFANA_URL;
  if (!grafana) {
    return null;
  }
  return (
    <p className={styles.line}>
      <a
        className={styles.link}
        href={`${grafana}${GRAFANA_DASHBOARD_PATH}`}
        target="_blank"
        rel="noreferrer"
      >
        {GRAFANA_LINK_TEXT}
      </a>
    </p>
  );
}
