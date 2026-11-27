# The session token lives in an HttpOnly cookie

After sign-in the backend sets the JWT as an HttpOnly, `SameSite=Strict` cookie, and that cookie is the only way to authenticate (no `Authorization` header). We chose it over keeping the token in browser storage because script on the page can never read an HttpOnly cookie, so a cross-site scripting flaw can't steal the session, and because the browser sends it on the WebSocket upgrade too, which can't carry custom headers. The cost is CSRF, which we handle with `SameSite=Strict` plus an `Origin` check on every state-changing request; and `curl` needs a cookie jar.

## Consequences

- Logout is a server call that clears the cookie; the token itself stays valid until it expires (no revocation in 04).
- The planned Django identity service must set the same cookie on the same origin (through nginx), and its refresh must work through a cookie too.
- Update, 2026-11-27: the identity service now sets the cookies, on the same origin through nginx (ADR 0011): `plantwatch_session` holds an RS256 access token for 5 minutes (path `/api`), and a second HttpOnly, `SameSite=Strict` cookie, `plantwatch_refresh` (path `/api/auth`, so it never travels with device requests), lets the console get a new one with the grants read again. A session ends 8 hours after sign-in; refreshing never extends it. Logout now ends the refresh token at once; an access token already issued lives out its minutes. The same `Origin` check guards the identity service's writes.
