package main

import "testing"

func TestDecideDispatch(t *testing.T) {
	cases := []struct{ name, status, want string }{
		{"offline device gets follow-up", "offline", "follow_up"},
		{"reporting device stays monitored", "online", "monitor"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := decideDispatch(DeviceUpdate{DeviceID: "pump-17", Status: tc.status, WorkOrder: "WO-184"})
			if got.Status != tc.want {
				t.Fatalf("status = %q, want %q", got.Status, tc.want)
			}
		})
	}
}
