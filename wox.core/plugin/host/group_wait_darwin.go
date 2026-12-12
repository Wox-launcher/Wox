package host

/*
#include <sys/wait.h>
#include <errno.h>
static int wait_group_leader(int pid){
 siginfo_t info;
 int status;
 do {status=waitid(P_PID,pid,&info,WEXITED|WNOWAIT);} while(status==-1 && errno==EINTR);
 return status==0;
}
*/
import "C"

func waitGroupLeader(pid int) bool { return C.wait_group_leader(C.int(pid)) != 0 }
