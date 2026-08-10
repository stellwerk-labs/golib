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
