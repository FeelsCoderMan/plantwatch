import { useEffect, useState } from "react";
import { HISTORY_PAGE } from "@/api/constants";
import { usersMessage } from "@/api/errorMessages";
import { asError } from "@/api/errors";
import type { Catalog, HistoryEntry } from "@/api/schema";
import { fetchHistory } from "@/api/users";
import { HISTORY_TEXT } from "@/features/admin-panel/constants";
import { historyLines } from "@/features/admin-panel/history";
import { formatTimestamp } from "@/lib/format";
import styles from "@/features/admin-panel/History/History.module.css";

type Props = {
  catalog: Catalog;
  username: string;
  requestTimeoutMs: number;
};

// History is a user's history in sentences, newest first, read when shown;
// Show older reads the page before the last one shown.
export function History({ catalog, username, requestTimeoutMs }: Props) {
  const [entries, setEntries] = useState<HistoryEntry[]>([]);
  const [more, setMore] = useState(false); // a full page came: there may be older ones
  const [problem, setProblem] = useState<string>();

  useEffect(() => {
    let current = true;
    fetchHistory(username, requestTimeoutMs)
      .then((page) => {
        if (current) {
          setEntries(page);
          setMore(isFullPage(page));
        }
      })
      .catch((e: unknown) => {
        if (current) {
          setProblem(usersMessage(asError(e), "see"));
        }
      });
    return () => {
      current = false;
    };
  }, [username, requestTimeoutMs]);

  async function showOlder(before: string) {
    try {
      const page = await fetchHistory(username, requestTimeoutMs, before);
      setEntries((shown) => [...shown, ...page]);
      setMore(isFullPage(page));
    } catch (e) {
      setProblem(usersMessage(asError(e), "see"));
    }
  }

  const last = entries.at(-1);
  return (
    <section aria-label={HISTORY_TEXT.heading} className={styles.history}>
      <h3 className={styles.heading}>{HISTORY_TEXT.heading}</h3>
      {problem && (
        <p role="alert" className={styles.problem}>
          {problem}
        </p>
      )}
      <ol className={styles.list}>
        {historyLines(entries, catalog).map((line) => (
          <li key={line.key} className={styles.line}>
            <time className={styles.time} dateTime={line.at.toISOString()}>
              {formatTimestamp(line.at)}
            </time>
            <span>{line.sentence}</span>
          </li>
        ))}
      </ol>
      {more && last && (
        <button type="button" className={styles.older} onClick={() => void showOlder(last.cursor)}>
          {HISTORY_TEXT.showOlder}
        </button>
      )}
    </section>
  );
}

// isFullPage reports whether a page came full, so older entries may remain.
function isFullPage(page: readonly HistoryEntry[]): boolean {
  return page.length >= HISTORY_PAGE;
}
