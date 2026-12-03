package host

import (
	"fmt"
	"os/exec"
	"sync"
	"unsafe"
	"wox/util/processmemory"
	"wox/util/shell"

	"golang.org/x/sys/windows"
)

var resumeHostProcess = windows.NewLazySystemDLL("ntdll.dll").NewProc("NtResumeProcess")

// startHostGroup assigns the suspended interpreter before it can spawn any children.
// Each job has its own non-inheritable handle, so closing one stops only that plugin.
func startHostGroup(cmd *exec.Cmd) (*processGroup, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	closeJob := func() { _ = windows.CloseHandle(job) }
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		closeJob()
		return nil, err
	}
	shell.PrepareLifetimeBoundCmd(cmd)
	if err = cmd.Start(); err != nil {
		closeJob()
		return nil, err
	}
	process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.PROCESS_SUSPEND_RESUME, false, uint32(cmd.Process.Pid))
	if err == nil {
		defer windows.CloseHandle(process)
		err = windows.AssignProcessToJobObject(job, process)
		if err == nil {
			if status, _, _ := resumeHostProcess.Call(uintptr(process)); uint32(status) != 0 {
				err = fmt.Errorf("resume host: NTSTATUS %#x", status)
			}
		}
	}
	if err != nil {
		closeJob()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, err
	}
	// Serialize membership queries with handle close to avoid sampling a reused handle.
	var mu sync.Mutex
	return &processGroup{stop: func() {
		mu.Lock()
		defer mu.Unlock()
		if job != 0 {
			closeJob()
			job = 0
		}
	}, members: func() ([]processmemory.DescendantProcess, error) {
		mu.Lock()
		defer mu.Unlock()
		if job == 0 {
			return nil, nil
		}
		return jobMembers(job)
	}}, nil
}

// jobMembers queries job membership rather than ancestry so explicit breakaways are excluded.
func jobMembers(job windows.Handle) ([]processmemory.DescendantProcess, error) {
	for slots := 32; slots <= 1<<20; slots *= 2 {
		// Two DWORD counts followed by an array of ULONG_PTR process IDs.
		buffer := make([]uintptr, slots+8/int(unsafe.Sizeof(uintptr(0))))
		err := windows.QueryInformationJobObject(job, windows.JobObjectBasicProcessIdList, uintptr(unsafe.Pointer(&buffer[0])), uint32(len(buffer))*uint32(unsafe.Sizeof(uintptr(0))), nil)
		if err == windows.ERROR_MORE_DATA {
			continue
		}
		if err != nil {
			return nil, err
		}
		count := (*[2]uint32)(unsafe.Pointer(&buffer[0]))[1]
		ids := buffer[8/int(unsafe.Sizeof(uintptr(0))):]
		if int(count) > len(ids) {
			continue
		}
		children, err := processmemory.ListProcesses()
		if err != nil {
			return nil, err
		}
		names := map[int]processmemory.DescendantProcess{}
		for _, child := range children {
			names[child.ProcessID] = child
		}
		members := make([]processmemory.DescendantProcess, 0, count)
		for _, id := range ids[:count] {
			child := names[int(id)]
			child.ProcessID = int(id)
			members = append(members, child)
		}
		return members, nil
	}
	return nil, fmt.Errorf("job membership exceeds supported snapshot size")
}
