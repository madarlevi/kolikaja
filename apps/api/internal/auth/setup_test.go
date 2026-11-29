// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package auth

import "testing"

func TestSetupHostAllowed(t *testing.T) {
	for _, tc := range []struct {
		host, public string
		want         bool
	}{
		{"192.168.0.5:8080", "", true},
		{"10.0.0.2", "", true},
		{"[::1]:8080", "", true},
		{"[fe80::1]", "", true},
		{"::1", "", true},
		{"localhost:8080", "", true},
		{"LOCALHOST", "", true},
		{"nas:8080", "", true},
		{"nas.", "", true},
		{"kolikaja.local", "", true},
		{"Kolikaja.LAN:8080", "", true},
		{"server.home.arpa", "", true},
		{"kolikaja.internal.", "", true},
		{"menza.example.org", "menza.example.org", true},
		{"MENZA.example.org:443", "https://ignored", false},
		{"menza.example.org:443", "menza.example.org:8443", true},
		{"evil.example.com", "", false},
		{"evil.example.com:8080", "menza.example.org", false},
		{"rebind.attacker.test", "", false},
		{"local", "", true}, // single label
		{".local", "", false},
		{"notlan.com", "", false},
		{"evil.lan.example.com", "", false},
		{"", "", false},
		{"a b", "", false},
		{"user@host.example", "", false},
	} {
		if got := SetupHostAllowed(tc.host, tc.public); got != tc.want {
			t.Errorf("SetupHostAllowed(%q, %q) = %v, want %v", tc.host, tc.public, got, tc.want)
		}
	}
}
