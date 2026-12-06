package subsystem

import (
	"testing"
)

func TestFindCgroupMountPoint(t *testing.T) {
	for _, name := range []string{"memory", "cpu", "cpuset"} {
		cgroupPath, err := findCgroupMountPoint(name)
		t.Logf("%s cgroup mount point: %s, err: %v", name, cgroupPath, err)
	}
}
