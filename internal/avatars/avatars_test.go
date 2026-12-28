package avatars

import (
	"net/http/httptest"
	"testing"
)

func TestWanted(t *testing.T) {
	for query, want := range map[string]int{"": 128, "?size=xsmall": 16, "?size=small&format=svg": 24,
		"?size=medium&format=png": 32, "?size=large": 48, "?size=xlarge": 128, "?size=": -1, "?size=16": -1, "?format=jpeg": -1} {
		side, err := wanted(httptest.NewRequest("GET", "/x"+query, nil))
		if want == -1 {
			if err == nil {
				t.Errorf("%q gave %d", query, side)
			}
			continue
		}
		if err != nil || side != want {
			t.Errorf("%q = %d, %v; want %d", query, side, err, want)
		}
	}
}
