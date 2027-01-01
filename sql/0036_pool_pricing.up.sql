-- sql/0036_pool_pricing.up.sql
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

BEGIN;

-- What a square costs and what each period pays, in cents. They're only shown to
-- players: SqMGR doesn't handle any money. Payouts are keyed by number set type,
-- for example {"q1": 10000, "final": 25000}.
ALTER TABLE pools ADD COLUMN square_price BIGINT;
ALTER TABLE pools ADD COLUMN payouts JSONB NOT NULL DEFAULT '{}';

COMMIT;
