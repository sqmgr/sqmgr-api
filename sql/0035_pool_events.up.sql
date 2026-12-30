-- sql/0035_pool_events.up.sql
--
-- This program is free software: you can redistribute it and/or modify
-- it under the terms of the GNU Affero General Public License as published by
-- the Free Software Foundation, either version 3 of the License, or
-- (at your option) any later version.
--
-- This program is distributed in the hope that it will be useful,
-- but WITHOUT ANY WARRANTY; without even the implied warranty of
-- MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
-- GNU Affero General Public License for more details.
--
-- You should have received a copy of the GNU Affero General Public License
-- along with this program.  If not, see <https://www.gnu.org/licenses/>.

BEGIN;

-- Records how pools get set up and how players find them, to tell which features
-- help. It deliberately doesn't say who did it.
CREATE TABLE pool_events (
    id      BIGSERIAL PRIMARY KEY,
    pool_id BIGINT    NOT NULL REFERENCES pools (id) ON DELETE CASCADE,
    event   TEXT      NOT NULL,
    detail  TEXT      NOT NULL DEFAULT '',
    created TIMESTAMP NOT NULL DEFAULT (NOW() AT TIME ZONE 'utc')
);

CREATE INDEX pool_events_pool_id_idx ON pool_events (pool_id);
CREATE INDEX pool_events_event_idx ON pool_events (event, created);

COMMIT;
