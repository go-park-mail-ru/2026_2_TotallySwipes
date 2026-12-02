package onlineconf_test

import (
	"encoding/json"
	"os"
	"strconv"
	"testing"

	"dating-app/pkg/onlineconf"
)

func TestBucketVectors(t *testing.T) {
	raw, err := os.ReadFile("../testdata/buckets.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors []struct {
		Scope, Name, Salt string
		UserID            string `json:"user_id"`
		Bucket            int
	}
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatal(err)
	}
	if len(vectors) == 0 {
		t.Fatal("no vectors")
	}
	for _, v := range vectors {
		id, _ := strconv.ParseInt(v.UserID, 10, 64)
		if got := onlineconf.Bucket(v.Scope, v.Name, v.Salt, id); got != v.Bucket {
			t.Errorf("Bucket(%s.%s, %s, %s) = %d, want %d", v.Scope, v.Name, v.Salt, v.UserID, got, v.Bucket)
		}
	}
}

func flag(percent int) onlineconf.Flag {
	return onlineconf.Flag{Scope: "matching", Name: "timepad_enabled", Enabled: true, RolloutPercent: percent, RolloutSalt: "k3f9a1"}
}

func TestEvaluateBoundaries(t *testing.T) {
	for id := int64(1); id <= 2000; id++ {
		if r := onlineconf.Evaluate(flag(0), id); r.Enabled || r.Reason != onlineconf.ReasonOutsideRollout {
			t.Fatalf("0%%: user %d got %+v", id, r)
		}
		if r := onlineconf.Evaluate(flag(100), id); !r.Enabled || r.Reason != onlineconf.ReasonRollout {
			t.Fatalf("100%%: user %d got %+v", id, r)
		}
	}
}

func TestEvaluateStableAndMonotonic(t *testing.T) {
	in := 0
	const n = 100000
	for id := int64(1); id <= n; id++ {
		a, b := onlineconf.Evaluate(flag(10), id), onlineconf.Evaluate(flag(10), id)
		if a.Enabled != b.Enabled || *a.Bucket != *b.Bucket {
			t.Fatalf("user %d: unstable result", id)
		}
		if a.Enabled {
			in++
			if !onlineconf.Evaluate(flag(25), id).Enabled {
				t.Fatalf("user %d dropped out when 10%% → 25%%", id)
			}
		}
	}
	share := float64(in) / n * 100
	if share < 9 || share > 11 {
		t.Fatalf("share at 10%% = %.2f%%", share)
	}
}

func TestEvaluateOrder(t *testing.T) {
	f := flag(10)
	f.Include = []int64{104, 230}
	f.Exclude = []int64{230}

	cases := []struct {
		name   string
		f      onlineconf.Flag
		user   int64
		want   bool
		reason string
	}{
		{"rollout in (bucket 865)", f, 311, true, onlineconf.ReasonRollout},
		{"rollout out (bucket 2099)", f, 412, false, onlineconf.ReasonOutsideRollout},
		{"include beats percent", f, 104, true, onlineconf.ReasonIncluded},
		{"exclude beats include", f, 230, false, onlineconf.ReasonExcluded},
		{"guest", f, 0, false, onlineconf.ReasonAnonymous},
	}
	disabled := f
	disabled.Enabled = false
	cases = append(cases, struct {
		name   string
		f      onlineconf.Flag
		user   int64
		want   bool
		reason string
	}{"global off beats include", disabled, 104, false, onlineconf.ReasonGloballyDisabled})

	for _, tc := range cases {
		r := onlineconf.Evaluate(tc.f, tc.user)
		if r.Enabled != tc.want || r.Reason != tc.reason {
			t.Errorf("%s: got %v/%s, want %v/%s", tc.name, r.Enabled, r.Reason, tc.want, tc.reason)
		}
		if (r.Reason == onlineconf.ReasonRollout || r.Reason == onlineconf.ReasonOutsideRollout) != (r.Bucket != nil) {
			t.Errorf("%s: bucket presence mismatch", tc.name)
		}
	}
}
