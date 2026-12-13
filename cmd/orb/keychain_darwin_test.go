//go:build darwin && cgo

package main

import (
	"crypto/rand"
	"os"
	"testing"
)

func TestNativeKeychain(t *testing.T) {
	if os.Getenv("ORB_TEST_KEYCHAIN") != "1" {
		t.Skip("set ORB_TEST_KEYCHAIN=1 to test a disposable macOS Keychain entry")
	}
	k := macKeychain{"com.vicentereig.orb.cli.test." + rand.Text()}
	t.Cleanup(func() {
		if err := k.remove(); err != nil {
			t.Error(err)
		}
	})
	for _, value := range []string{"synthetic-one", "synthetic-two"} {
		if err := k.save(value); err != nil {
			t.Fatal(err)
		}
		if got, err := k.get(); err != nil || got != value {
			t.Fatalf("Keychain read failed: %v", err)
		}
	}
	if err := k.remove(); err != nil {
		t.Fatal(err)
	}
	if got, err := k.get(); err != nil || got != "" {
		t.Fatalf("Keychain deletion failed: %v", err)
	}
}
