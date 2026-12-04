package main

import "testing"

func TestValidateAccessConfig(t *testing.T) {
	tests := []struct {
		address string
		code    string
		optOut  bool
		ok      bool
	}{
		{address: "127.0.0.1:8080", ok: true},
		{address: "[::1]:8080", ok: true},
		{address: "0.0.0.0:8080"},
		{address: ":8080"},
		{address: "0.0.0.0:8080", code: "test-code", ok: true},
		{address: "0.0.0.0:8080", optOut: true, ok: true},
	}
	for _, test := range tests {
		if err := validateAccessConfig(test.address, test.code, test.optOut); (err == nil) != test.ok {
			t.Errorf("validateAccessConfig(%q, configured=%t, optOut=%t) = %v", test.address, test.code != "", test.optOut, err)
		}
	}
}
