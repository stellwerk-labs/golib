# hnats

`hnats` is the JetStream implementation of `hmessaging`.

- `Publisher.Publish` is synchronous and succeeds only after a JetStream `PubAck`.
- `Nats-Msg-Id` carries the stable message ID for server-side duplicate suppression.
- Streams enable per-message TTL and therefore require NATS Server 2.11 or newer.
- Durable consumers use explicit acknowledgements. Successful handlers ACK. Retryable failures NAK with a delay. Terminal or exhausted messages are durably published to `po.dlq.<original-subject>` before the source message is terminated.
- If DLQ publication fails, the source message is NAKed and retained. A terminal message is never discarded merely because the DLQ is unavailable.
- `PO_EVENTS` uses `LimitsPolicy`, allowing CP, DP, IAM, and future services to own independent durable consumers without stealing events from each other.

`EnsureStandardStreams` is intended for development and self-hosted bootstrap.
Production operators should provision topology declaratively and give each
service subject-scoped publish/subscribe permissions without JetStream
administration access.
