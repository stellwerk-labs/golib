# reliableoutbox

This package owns the broker-neutral transactional outbox algorithm. A `Store` returns durable pending messages and removes them only after `hmessaging.Publisher.Publish` succeeds.

The transport adapter is responsible for defining success. The NATS implementation returns success only after receiving a JetStream `PubAck`, so an outbox row is never removed after a Core NATS fire-and-forget publish.
