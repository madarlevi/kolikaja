// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package flows

import (
	"net/http"
	"strings"
	"testing"

	"github.com/madarlevi/kolikaja/apps/api/tests/testenv"
)

// Without UNSPLASH_ACCESS_KEY there are no internet photos (docs/DECISIONS.md T-69): meta says
// so, meals carry stock_photo null, nothing is queued, and the moderator operations answer 403
// feature_disabled.
func TestStockPhotosOffWithoutKey(t *testing.T) {
	testenv.Require(t, env)
	var m struct {
		StockPhotosAvailable *bool     `json:"stock_photos_available"`
		Sources              *[]string `json:"stock_photo_sources_available"`
	}
	env.Do(t, http.MethodGet, testenv.V1+"/meta", "", nil).Decode(t, &m)
	if m.StockPhotosAvailable == nil || *m.StockPhotosAvailable {
		t.Fatalf("meta.stock_photos_available: %v", m.StockPhotosAvailable)
	}
	if m.Sources == nil || len(*m.Sources) != 0 {
		t.Fatalf("meta.stock_photo_sources_available: %v", m.Sources)
	}
	admin := env.NewUser(t)
	d := env.NewDormitory(t, admin, "private", "invite_only")
	env.NewMenu(t, d, env.Today(), "lunch", "published")
	base := testenv.V1 + "/dormitories/" + d.String()
	res := env.Do(t, http.MethodGet, base+"/menus/today", admin.Token, nil)
	if res.Status != 200 || !strings.Contains(string(res.Body), `"stock_photo":null`) {
		t.Fatalf("today: %d %s", res.Status, res.Body)
	}
	if n := env.Count(t, `SELECT count(*) FROM stock_photos WHERE dormitory_id = $1`, d); n != 0 {
		t.Errorf("%d dishes queued without a key", n)
	}
	res = env.Do(t, http.MethodGet, base, admin.Token, nil)
	if !strings.Contains(string(res.Body), `"stock_photos_enabled":true`) {
		t.Errorf("dormitory settings: %s", res.Body)
	}
	for _, r := range []testenv.Response{
		env.Do(t, http.MethodGet, base+"/stock-photos/search?q=leves", admin.Token, nil),
		env.Do(t, http.MethodPut, base+"/stock-photos", admin.Token, map[string]any{"dish_name": "Leves", "mode": "none"}),
	} {
		if r.Status != 403 || r.ErrorCode() != "feature_disabled" {
			t.Errorf("without a key: %d %s", r.Status, r.Body)
		}
	}
}
