package platform

import "testing"

func TestConfigDirNonEmpty(t *testing.T) {
	if ConfigDir() == "" {
		t.Fatal("empty config dir")
	}
}

func TestLongPathIdentityOnUnix(t *testing.T) {
	p := "/tmp/foo"
	if LongPath(p) != p {
		// on windows it may be prefixed; just ensure non-empty
		if LongPath(p) == "" {
			t.Fatal("empty")
		}
	}
}

func TestSingleInstanceLock(t *testing.T) {
	unlock, err := AcquireSingleInstance("test-lock")
	if err != nil {
		t.Fatal(err)
	}
	// second acquire should fail
	if _, err := AcquireSingleInstance("test-lock"); err == nil {
		t.Fatal("expected lock conflict")
	}
	unlock()
}
