// Command tree samples a process and all descendants without adding work to Wox.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"wox/util/processmemory"
)

type usage struct {
	Parent int
	Name   string
	Bytes  uint64
	CPU    int64
}

// Read a fresh process tree for every request so hosts and transient helpers
// are attributed to the right supervisor even when other copies of Wox run.
func sample(root int) (map[int]usage, error) {
	children, err := processmemory.ListDescendantProcesses(root)
	if err != nil {
		return nil, err
	}
	tree := make(map[int]usage)
	for _, proc := range append(children, processmemory.DescendantProcess{ProcessID: root, Name: "supervisor"}) {
		mem, memErr := processmemory.GetProcessMemoryBytes(proc.ProcessID)
		cpu, cpuErr := processmemory.ProcessCPUTime(proc.ProcessID)
		if memErr != nil || cpuErr != nil {
			// A helper can exit between listing and sampling.
			if proc.ProcessID != root {
				continue
			}
			return nil, fmt.Errorf("cannot sample supervisor %d", root)
		}
		tree[proc.ProcessID] = usage{proc.ParentProcessID, proc.Name, mem, cpu.Nanoseconds()}
	}
	return tree, nil
}

// The driver owns the pipe. EOF ends the sampler even if the run fails.
func main() {
	in := bufio.NewReader(os.Stdin)
	out := json.NewEncoder(os.Stdout)
	for {
		var root int
		if _, err := fmt.Fscan(in, &root); err != nil {
			return
		}
		tree, err := sample(root)
		if err != nil || out.Encode(tree) != nil {
			os.Exit(1)
		}
	}
}
