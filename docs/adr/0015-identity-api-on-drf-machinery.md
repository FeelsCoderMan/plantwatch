# Identity's API uses DRF's authentication, permissions, serializers and viewsets

The identity service's API turned DRF's machinery off and redid it by hand in every view: each handler read the session cookie and checked the caller's capability itself, parsed its body with hand-written type checks, shaped its answer by hand, and mapped the account rules' refusals to codes in its own try/except. Adding a read or a write meant touching five places. We put the API on DRF's own parts, each in one module of `identity/api/`:

- `authentication.py`: `CookieJWTAuthentication` checks the `plantwatch_session` access token only. `request.auth` is its session; `request.user` is the user it names, read from the database the first time something asks.
- `permissions.py`: `SameOriginWrites` (ADR 0009); `HasCapability`, which reads the viewset's own action → Capability table on every call (401 for a gone or deactivated user, 403 without the Capability, and an action the table leaves out refused, never allowed by accident); `HasSession` for "who am I", which reads the token alone.
- `serializers.py`: every body and query is read through strict fields, each accepting exactly one JSON type and naming our error code for each refusal; every problem is reported at once, in field order. A DRF code no field translates is a 500, never a made-up code.
- `errors.py`: one table answers each refusal of the account rules with its status, code and field; no view catches one, except `login` and `refresh` catching `Refused` (a refused sign-in is logged; a refused refresh clears the cookies).
- `viewsets.py`: `SessionViewSet` at `/api/auth/` and `UserViewSet` at `/api/users/`, on one `SimpleRouter` without trailing slashes (the paths the console and nginx already use), looked up by any username.

We chose DRF's own parts over a lighter hand-rolled layer because each is the place a Django reader looks first and each removes a step from every endpoint. The account rules stay in `access/accounts.py` as before: we kept that module whole rather than splitting it into services and selectors, since the API layer, not the domain, was where an addition cost five edits.

## Consequences

- The API contract is unchanged (the existing API tests pass as they were), with one visible difference: a body with several problems is told all of them, as rule 8's array.
- Adding to the API: a read is an action, its Capability entry and a serializer; a write is also a function in `access/accounts.py`; a refusal is an exception in `access/exceptions.py` and a row in the error table. Guard tests fail when an action has no Capability entry or an input field can refuse with an untranslated code.
- DRF's stock fields aren't used for input: they accept "0" as a number, a number as text, trim whitespace, and take a time without its zone, all of which the contract refuses.
- A username named like an action (`catalog`) stays reserved: the router routes `users/catalog` before `users/<username>`.
- A method an endpoint doesn't take is a 405 before any capability is checked.
