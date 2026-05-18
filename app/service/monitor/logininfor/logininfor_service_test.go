package logininfor

import "testing"

func TestIPLockAfterThreeFailures(t *testing.T) {
	ipaddr := "127.0.0.1-test"

	RemoveIPPasswordCounts(ipaddr)
	UnlockIP(ipaddr)

	if CheckIPLock(ipaddr) {
		t.Fatal("ip should not be locked initially")
	}

	if n := SetIPPasswordCounts(ipaddr); n != 1 {
		t.Fatalf("expected first failure count 1, got %d", n)
	}
	if CheckIPLock(ipaddr) {
		t.Fatal("ip should not be locked after first failure")
	}

	if n := SetIPPasswordCounts(ipaddr); n != 2 {
		t.Fatalf("expected second failure count 2, got %d", n)
	}
	if CheckIPLock(ipaddr) {
		t.Fatal("ip should not be locked after second failure")
	}

	if n := SetIPPasswordCounts(ipaddr); n != 3 {
		t.Fatalf("expected third failure count 3, got %d", n)
	}
	if !CheckIPLock(ipaddr) {
		t.Fatal("ip should be locked after third failure")
	}

	RemoveIPPasswordCounts(ipaddr)
	UnlockIP(ipaddr)
}
