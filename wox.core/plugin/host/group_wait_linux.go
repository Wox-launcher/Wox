package host

import "golang.org/x/sys/unix"

// waitGroupLeader observes exit without releasing the PID for reuse.
func waitGroupLeader(pid int) bool {
	var status unix.Siginfo
	for {
		err := unix.Waitid(unix.P_PID, pid, &status, unix.WEXITED|unix.WNOWAIT, nil)
		if err != unix.EINTR {
			return err == nil
		}
	}
}
