package main

import "testing"

func TestStationAttachFlagDetection(t *testing.T) {
	cases := []struct {
		args    []string
		present bool
		url     string
	}{
		{[]string{"station", "--attach", "http://127.0.0.1:8139/invc"}, true, "http://127.0.0.1:8139/invc"},
		{[]string{"app", "--remote=https://host.ts.net/invc", "--kiosk"}, true, "https://host.ts.net/invc"},
		{[]string{"kiosk", "--attach"}, true, ""},
		{[]string{"station", "--attach", "--kiosk"}, true, ""},
		{[]string{"station", "--fullscreen"}, false, ""},
		{[]string{"list", "--attach", "http://x"}, false, ""},
		{[]string{}, false, ""},
	}
	for _, tc := range cases {
		present, url := stationAttachFlag(tc.args)
		if present != tc.present || url != tc.url {
			t.Errorf("stationAttachFlag(%v) = (%v,%q), want (%v,%q)", tc.args, present, url, tc.present, tc.url)
		}
	}
}
