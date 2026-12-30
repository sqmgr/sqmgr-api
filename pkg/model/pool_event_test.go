/*
Copyright (C) 2026 Tom Peters

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program.  If not, see <https://www.gnu.org/licenses/>.
*/

package model

import (
	"context"
	"os"
	"testing"

	"github.com/onsi/gomega"
)

func TestRecordEvent(t *testing.T) {
	if len(os.Getenv("INTEGRATION")) == 0 {
		t.Skip("skipping. to run, use -integration flag")
	}

	g := gomega.NewWithT(t)
	m := New(getDB())
	ctx := context.Background()

	user, err := m.GetUser(ctx, IssuerSqMGR, randString())
	g.Expect(err).Should(gomega.Succeed())
	pool, err := m.NewPool(ctx, user.ID, "Test for Events", GridTypeStd100, "my-password", NumberSetConfigStandard)
	g.Expect(err).Should(gomega.Succeed())

	g.Expect(pool.RecordEvent(ctx, "arrived", "qr")).Should(gomega.Succeed())
	g.Expect(pool.RecordEvent(ctx, "setup-hidden", "")).Should(gomega.Succeed())

	var count int
	g.Expect(m.DB.QueryRow("SELECT COUNT(*) FROM pool_events WHERE pool_id = $1 AND created > (NOW() AT TIME ZONE 'utc') - INTERVAL '1 minute'", pool.ID()).Scan(&count)).Should(gomega.Succeed())
	g.Expect(count).Should(gomega.Equal(2))
}
