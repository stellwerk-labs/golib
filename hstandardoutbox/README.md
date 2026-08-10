# hstandardoutbox

`hstandardoutbox` persists `hmessaging.Message` values in PostgreSQL and implements `hmessaging/reliableoutbox.Store`.

The existing `pending_event_messages` schema is deliberately retained. Its historical `routing_key` column stores the transport-neutral subject, and the historical `exchange` column is populated with the previous exchange name for rolling-upgrade compatibility. No old migration is edited and no destructive schema migration is required.

After every service has completed the NATS migration, a later cleanup release may remove the unused `exchange` column. That cleanup must not be mixed into the broker cutover.
