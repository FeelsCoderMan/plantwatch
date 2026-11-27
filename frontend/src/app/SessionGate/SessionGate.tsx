import { useEffect, useState, type ReactNode } from "react";
import type { Backoff } from "@/live/backoff";
import { renewWithBackoff } from "@/live/renewal";
import { asError, isSessionRefused } from "@/api/errors";
import { setSessionRenewer } from "@/api/http";
import { messageFor } from "@/api/errorMessages";
import type { Session } from "@/api/schema";
import { fetchSession, onSessionRenewed, refreshSession, signOut } from "@/api/session";
import { MAX_TIMER_MS, RENEW_AT_SHARE, SESSION_TEXT } from "@/app/constants";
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
  renewBackoff: Backoff; // waits between refresh attempts while the identity service can't be reached
  children: (controls: SessionControls) => ReactNode;
};

// SessionGate shows the console only to a signed-in User. On load it asks
// the identity service who is signed in; when a session ends it returns to
// sign-in with a notice saying so. While signed in it keeps the session: it
// refreshes the short-lived access token ahead of time, and takes in every
// renewed session (new Capabilities change what the console shows). Only a
// refused refresh ends the session; an unreachable identity service is
// tried again, never a sign-out.
export function SessionGate({ requestTimeoutMs, renewBackoff, children }: Props) {
  const [gate, setGate] = useState<Gate>({ kind: "checking" });
  const signedIn = gate.kind === "signedIn";
  const expiresAt = gate.kind === "signedIn" ? gate.session.expiresAt.getTime() : undefined;

  useEffect(() => {
    if (!signedIn) {
      return;
    }
    return onSessionRenewed((session) => {
      setGate({ kind: "signedIn", session });
    });
  }, [signedIn]);

  useEffect(() => {
    if (!signedIn) {
      return;
    }
    setSessionRenewer(refreshSession); // a request refused for an expired access token refreshes, then retries
    return () => {
      setSessionRenewer(undefined);
    };
  }, [signedIn]);

  useEffect(() => {
    if (expiresAt === undefined) {
      return;
    }
    let stopRenewing: (() => void) | undefined;
    const timer = setTimeout(() => {
      stopRenewing = renewWithBackoff(requestTimeoutMs, renewBackoff, {
        onEnded: () => {
          setGate({ kind: "signedOut", notice: SESSION_TEXT.ended, problem: undefined });
        },
      });
    }, renewDelay(expiresAt));
    return () => {
      clearTimeout(timer);
      stopRenewing?.();
    };
  }, [expiresAt, requestTimeoutMs, renewBackoff]);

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

// renewDelay is how long until the access token expiring at expiresAt is
// refreshed: RENEW_AT_SHARE of the time it has left (for a fresh token, 80%
// of its life; after a page reload, a little later, with the 401 retry
// behind it), never longer than a timer can wait.
function renewDelay(expiresAt: number): number {
  return Math.min(MAX_TIMER_MS, Math.max(0, (expiresAt - Date.now()) * RENEW_AT_SHARE));
}
