-- sql/0037_game_payouts.up.sql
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

-- Payouts of the games that don't pay what the rest of the pool does, keyed by
-- grid ID, for example {"12": {"final": 50000}}. A game that isn't in here pays
-- what's in the payouts column.
ALTER TABLE pools ADD COLUMN game_payouts JSONB NOT NULL DEFAULT '{}';

COMMIT;
