package update

import (
	"testing"

	"z-ssh-mygo/backend/internal/models"
)

func TestClassifyRelease(t *testing.T) {
	for _, tc := range []struct {
		latest, skip       string
		available, skipped bool
	}{
		{"1.16.8", "", false, false}, {"v1.16.8+build", "", false, false}, {"1.16.7", "", false, false}, {"1.16.8-rc.1", "", false, false}, {"1.16.10", "", true, false}, {"1.16.10", "v1.16.10", false, true}, {"1.16.11", "1.16.10", true, false},
	} {
		r := models.UpdateCheckResult{CurrentVersion: "v1.16.8", LatestVersion: tc.latest}
		if err := classifyRelease(&r, tc.skip); err != nil || r.Available != tc.available || r.Skipped != tc.skipped {
			t.Errorf("%+v: %+v, %v", tc, r, err)
		}
	}
	if classifyRelease(&models.UpdateCheckResult{CurrentVersion: "1.16.8", LatestVersion: "invalid"}, "") == nil {
		t.Fatal("invalid version accepted")
	}
}
