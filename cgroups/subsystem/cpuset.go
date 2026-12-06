package subsystem

import (
	"io/ioutil"
	"os"
	"path"
	"strconv"

	"github.com/sirupsen/logrus"
)

// CpuSetSubSystem CPU 核数子系统
type CpuSetSubSystem struct {
	apply bool
}

// 返回 subsystem 名称
func (*CpuSetSubSystem) Name() string {
	return "cpuset"
}

// 设置 cgroup 可使用的 CPU 核数
func (c *CpuSetSubSystem) Set(cgroupPath string, res *ResourceConfig) error {
	if res.CpuSet == "" {
		return nil
	}
	subsystemCgroupPath, err := GetCgroupPath(c.Name(), cgroupPath, true)
	if err != nil {
		logrus.Errorf("get %s path, err: %v", cgroupPath, err)
		return err
	}
	c.apply = true
	if err := ioutil.WriteFile(path.Join(subsystemCgroupPath, "cpuset.cpus"), []byte(res.CpuSet), 0644); err != nil {
		logrus.Errorf("write cpuset.cpus, err: %v", err)
		return err
	}
	return nil
}

// 移除 cgroup 的 CPU 核数限制
func (c *CpuSetSubSystem) Remove(cgroupPath string) error {
	subsystemCgroupPath, err := GetCgroupPath(c.Name(), cgroupPath, false)
	if err != nil {
		return err
	}
	return os.RemoveAll(subsystemCgroupPath)
}

// 将进程添加到 cgroup 中
func (c *CpuSetSubSystem) Apply(cgroupPath string, pid int) error {
	if !c.apply {
		return nil
	}
	subsystemCgroupPath, err := GetCgroupPath(c.Name(), cgroupPath, false)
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
