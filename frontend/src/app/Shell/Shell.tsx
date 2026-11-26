import type { ReactNode } from "react";
import { APP_TITLE } from "@/lib/constants";
import styles from "@/app/Shell/Shell.module.css";

type Props = {
  status?: ReactNode; // what the header says under the title, if anything
  children: ReactNode;
};

// Shell is the signed-in console's frame: the title top-left, an optional
// status below it, then the content. (Signing in has its own centred card.)
export function Shell({ status, children }: Props) {
  return (
    <div className={styles.frame}>
      <header className={styles.header}>
        <h1 className={styles.title}>{APP_TITLE}</h1>
        {status}
      </header>
      <main>{children}</main>
    </div>
  );
}
