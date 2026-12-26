//go:build linux

package sys

import "testing"

// TestHibernateSupportedByKernelStates checks the /sys/power/state gate that
// decides whether the Hibernate command is offered on Linux.
func TestHibernateSupportedByKernelStates(t *testing.T) {
	cases := map[string]bool{
		"freeze mem disk":    true,
		"disk":               true,
		"freeze mem disk\n":  true,
		"freeze mem\n":       false,
		"":                   false,
		"  freeze   mem  \n": false,
	}
	for states, want := range cases {
		if got := hibernateSupportedByKernelStates(states); got != want {
			t.Errorf("hibernateSupportedByKernelStates(%q) = %v, want %v", states, got, want)
		}
	}
}

// TestHasHibernateSwap checks the /proc/swaps gate: zram-only swap cannot
// hold a hibernation image and must not enable the Hibernate command.
func TestHasHibernateSwap(t *testing.T) {
	header := "Filename\tType\tSize\tUsed\tPriority\n"
	cases := map[string]bool{
		header: false,
		"":     false,
		header + "/dev/zram0\tpartition\t524288\t0\t100\n":                                  false,
		header + "/swapfile\tfile\t1048576\t0\t-2\n":                                        true,
		header + "/dev/sda2\tpartition\t2097148\t0\t-2\n":                                   true,
		header + "/dev/zram0\tpartition\t524288\t0\t100\n/swapfile\tfile\t1048576\t0\t-2\n": true,
	}
	for swaps, want := range cases {
		if got := hasHibernateSwap(swaps); got != want {
			t.Errorf("hasHibernateSwap(%q) = %v, want %v", swaps, got, want)
		}
	}
}
