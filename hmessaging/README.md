# hmessaging

`hmessaging` defines the broker-neutral contracts used by the orchestrator.

- A `Message` has a stable ID, subject, immutable payload, headers, and optional expiry.
- A `Publisher` reports success only after the selected durable transport has accepted the message.
- A handler returns `nil` for success, `NewRetryErrorWithDelay` for retry, or `NewTerminalError` for a terminal failure.
- Delivery is at least once. Handlers must be idempotent by message or command ID.
- Existing control-plane CloudEvent type strings are their NATS subjects and remain wire-compatible.

Runner commands use `po.v1.orgs.<org>.runners.<runner>.commands`. Runner events use the corresponding `events.<type>` subject. Dynamic subject tokens accept only ASCII letters, digits, `_`, and `-`.

The shared `CreateJobCommand` payload is versioned by its containing
`CommandEnvelope` and lets runners decode commands without importing a service's
internal model module.

## Native execution identities

`NativeRunnerToken` maps a canonical nonzero registration UUID to `0-UUID`,
disjoint from supported letter-starting legacy Runner slugs. Domain IDs remain
human-readable; only native transport envelope/subject/consumer identity uses
this token.

`NativeMessageID` hashes the fixed JSON tuple `[org, token, direction, type, innerID]`
with SHA256 under `stellwerk-native-v1:`. Directions are `commands` or `events`;
organization/type tokens are bounded to 128 bytes and the unchanged UTF-8 inner ID
to 512 bytes. This scopes stream-wide broker deduplication without rewriting inner
CommandID/EventID. Call it with authenticated/frozen authority, not caller routing
fields. Updated legacy ingress must refuse the reserved native message-ID prefix;
old publishers must be upgraded or denied the shared stream before activation.
These pure helpers do not authenticate a site, authorize a Deployment, access a
broker or create another deduplication ledger.
