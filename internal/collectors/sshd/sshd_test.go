package sshd

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/collector/collectortest"
)

func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func TestLogins(t *testing.T) {
	for _, tt := range []struct {
		values         map[string]string
		root, password string
	}{
		{nil, "key_only", "yes"},
		{map[string]string{"permitrootlogin": "yes"}, "yes", "yes"},
		{map[string]string{"permitrootlogin": "yes", "passwordauthentication": "no"}, "key_only", "no"},
		{map[string]string{"passwordauthentication": "no", "usepam": "yes"}, "key_only", "yes"}, // PAM still asks
		{map[string]string{"passwordauthentication": "no", "usepam": "yes", "challengeresponseauthentication": "no"}, "key_only", "no"},
		{map[string]string{"authenticationmethods": "publickey,password publickey"}, "key_only", "no"},
		{map[string]string{"authenticationmethods": "publickey password", "permitrootlogin": "no"}, "no", "yes"},
	} {
		c := config{values: tt.values}
		if root, password := c.logins(); root != tt.root || password != tt.password {
			t.Errorf("%v: got %s, %s", tt.values, root, password)
		}
	}
}
