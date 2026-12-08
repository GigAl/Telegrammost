package app

import (
	"bytes"
	"image"
	_ "image/png"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSeasonalDatesInclusiveAndYearBoundary(t *testing.T) {
	tests := []struct{ date, want string }{
		{"2026-12-14", "default"}, {"2026-12-15", "winter"}, {"2026-12-31", "winter"},
		{"2027-01-01", "winter"}, {"2027-01-20", "winter"}, {"2027-01-21", "default"},
		{"2027-02-18", "default"}, {"2027-02-19", "february"}, {"2027-02-25", "february"}, {"2027-02-26", "default"},
		{"2028-02-28", "default"}, {"2028-02-29", "default"},
		{"2027-03-03", "default"}, {"2027-03-04", "march"}, {"2027-03-10", "march"}, {"2027-03-11", "default"},
		{"2027-04-27", "default"}, {"2027-04-28", "may"}, {"2027-05-03", "may"}, {"2027-05-04", "default"},
	}
	for _, test := range tests {
		at, err := time.ParseInLocation("2006-01-02", test.date, time.FixedZone("local", 3*3600))
		if err != nil {
			t.Fatal(err)
		}
		for _, hour := range []int{0, 23} {
			if got := seasonalLogo(at.Add(time.Duration(hour) * time.Hour)); got != test.want {
				t.Errorf("%s hour %d: %s", test.date, hour, got)
			}
		}
	}
}
func TestSeasonalAssetsAndHTTP(t *testing.T) {
	total := 0
	for _, key := range []string{"winter", "february", "march", "may"} {
		for _, ext := range []string{"png", "ico", "small", "large"} {
			data, err := seasonalAsset(key, ext)
			if err != nil || len(data) == 0 {
				t.Fatal(key, ext, err)
			}
			total += len(data)
			if ext == "png" {
				cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
				if err != nil || cfg.Width != 256 || cfg.Height != 256 {
					t.Fatal("unbounded logo image", key, cfg, err)
				}
			}
		}
	}
	if total > 150*1024 {
		t.Fatal("seasonal resources too large", total)
	}
	a := &app{}
	for _, url := range []string{"/logo.png", "/app.ico"} {
		w := httptest.NewRecorder()
		a.logoImage(w, httptest.NewRequest("GET", url, nil))
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || w.Body.Len() == 0 {
			t.Fatal("logo HTTP failed", url)
		}
	}
}
