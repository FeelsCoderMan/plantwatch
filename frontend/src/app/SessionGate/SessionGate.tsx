import { useEffect, useState, type ReactNode } from "react";
import { asError, isSessionRefused } from "@/api/errors";
import { messageFor } from "@/api/errorMessages";
import type { Session } from "@/api/schema";
import { fetchSession, signOut } from "@/api/session";
import { SESSION_TEXT } from "@/app/constants";
import { SignIn } from "@/features/session/SignIn/SignIn";

// SessionControls are what a signed-in console can do about its session.
export type SessionControls = {
  session: Session;
  signOut: () => void; // the operator signs out
  sessionEnded: () => void; // the backend refused the session
};

type Gate =
  | { kind: "checking" }
  | { kind: "signedOut"; notice: string | undefined; problem: string | undefined }
  | { kind: "signedIn"; session: Session };

type Props = {
  requestTimeoutMs: number;
  children: (controls: SessionControls) => ReactNode;
};

// SessionGate shows the console only to a signed-in User. On load it asks
// the backend who is signed in; when a session ends it returns to sign-in
// with a notice saying so.
export function SessionGate({ requestTimeoutMs, children }: Props) {
  const [gate, setGate] = useState<Gate>({ kind: "checking" });

  useEffect(() => {
    const controller = new AbortController();
    fetchSession(requestTimeoutMs, controller.signal).then(
      (session) => {
        setGate({ kind: "signedIn", session });
      },
      (error: unknown) => {
        if (!controller.signal.aborted) {
          setGate({ kind: "signedOut", notice: undefined, problem: problemFor(error) });
        }
      },
    );
    return () => {
      controller.abort();
    };
  }, [requestTimeoutMs]);

  if (gate.kind === "checking") {
    return null; // a moment, until the backend says who is signed in
  }
  if (gate.kind === "signedOut") {
    return (
      <SignIn
        notice={gate.notice}
        problem={gate.problem}
        requestTimeoutMs={requestTimeoutMs}
        onSignedIn={(session) => {
          setGate({ kind: "signedIn", session });
        }}
      />
    );
  }
  return children({
    session: gate.session,
    signOut: () => {
      setGate({ kind: "signedOut", notice: undefined, problem: undefined });
      void signOut(requestTimeoutMs).catch(() => undefined); // the screen has already moved on
    },
    sessionEnded: () => {
      setGate({ kind: "signedOut", notice: SESSION_TEXT.ended, problem: undefined });
    },
  });
}

// problemFor is the failure the sign-in screen shows after the first session
// check: none when there simply is no session, else why the check failed
// (e.g. the server was unreachable).
function problemFor(error: unknown): string | undefined {
  if (isSessionRefused(error)) {
    return undefined;
  }
  return messageFor(asError(error));
}
