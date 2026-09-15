-- BUS-001a: the realtime notification bus stores every notification in
-- bus_bus and wakes waiting streams over Redis. The reference names a channel
-- as a (model, id) pair, among them each user's own res.partner channel; godo
-- stores it as "res.partner,<id>".
--
-- The row is the source of truth: a stream replays everything newer than the
-- last id it saw, so a lost Redis wake-up cannot lose a notification. The
-- (channel, id) index serves both the replay and the forward query.
CREATE TABLE IF NOT EXISTS bus_bus (
    id SERIAL PRIMARY KEY,
    channel TEXT NOT NULL,
    message JSONB NOT NULL,
    create_date TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS bus_bus_channel_id_idx ON bus_bus (channel, id);
