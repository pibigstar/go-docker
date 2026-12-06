package subsystem

import (
	"bufio"
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/sirupsen/logrus"
)

// 获取cgroup在文件系统中的绝对路径
// autoCreate 为 true 时，路径不存在会自动创建
func GetCgroupPath(subsystem string, cgroupPath string, autoCreate bool) (string, error) {
	cgroupRootPath, err := findCgroupMountPoint(subsystem)
	if err != nil {
		logrus.Errorf("find cgroup mount point, err: %v", err)
		return "", err
	}
	cgroupTotalPath := path.Join(cgroupRootPath, cgroupPath)
	if _, err := os.Stat(cgroupTotalPath); err != nil {
		if os.IsNotExist(err) && autoCreate {
			if err := os.MkdirAll(cgroupTotalPath, 0755); err != nil {
				return "", err
			}
		} else if !os.IsNotExist(err) {
			return "", err
		}
	}

	return cgroupTotalPath, nil
}

// 找到挂载了 subsystem 的hierarchy cgroup根节点所在的目录
func findCgroupMountPoint(subsystem string) (string, error) {
	f, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return "", err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		fields := strings.Split(scanner.Text(), " ")
		// mountinfo 的最后一列是挂载选项，如 rw,memory
		if len(fields) < 5 {
			continue
		}
		for _, opt := range strings.Split(fields[len(fields)-1], ",") {
			if opt == subsystem {
				return fields[4], nil
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("cannot find %s cgroup mount point", subsystem)
}
