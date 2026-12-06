package subsystem

import (
	"io/ioutil"
	"os"
	"path"
	"strconv"

	"github.com/sirupsen/logrus"
)

// MemorySubSystem 内存子系统
type MemorySubSystem struct {
	apply bool
}

// 返回 subsystem 名称
func (*MemorySubSystem) Name() string {
	return "memory"
}

// 设置 cgroup 的内存限制
func (m *MemorySubSystem) Set(cgroupPath string, res *ResourceConfig) error {
	if res.MemoryLimit == "" {
		return nil
	}
	subsystemCgroupPath, err := GetCgroupPath(m.Name(), cgroupPath, true)
	if err != nil {
		logrus.Errorf("get %s path, err: %v", cgroupPath, err)
		return err
	}
	m.apply = true
	// 设置cgroup内存限制，
	// 将这个限制写入到cgroup对应目录的 memory.limit_in_bytes文件中即可
	if err := ioutil.WriteFile(path.Join(subsystemCgroupPath, "memory.limit_in_bytes"), []byte(res.MemoryLimit), 0644); err != nil {
		logrus.Errorf("write memory.limit_in_bytes, err: %v", err)
		return err
	}
	return nil
}

// 移除 cgroup 的内存限制
func (m *MemorySubSystem) Remove(cgroupPath string) error {
	subsystemCgroupPath, err := GetCgroupPath(m.Name(), cgroupPath, false)
	if err != nil {
		return err
	}
	return os.RemoveAll(subsystemCgroupPath)
}

// 将进程添加到 cgroup 中
func (m *MemorySubSystem) Apply(cgroupPath string, pid int) error {
	if !m.apply {
		return nil
	}
	subsystemCgroupPath, err := GetCgroupPath(m.Name(), cgroupPath, false)
	if err != nil {
		return err
	}
	tasksPath := path.Join(subsystemCgroupPath, "tasks")
	if err := ioutil.WriteFile(tasksPath, []byte(strconv.Itoa(pid)), os.ModePerm); err != nil {
		logrus.Errorf("write pid to tasks, path: %s, pid: %d, err: %v", tasksPath, pid, err)
		return err
	}
	return nil
}
