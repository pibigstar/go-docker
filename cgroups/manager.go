package cgroups

import (
	"github.com/sirupsen/logrus"

	"go-docker/cgroups/subsystem"
)

// CGroupManager 管理容器使用的 cgroup
type CGroupManager struct {
	// cgroup 在 hierarchy 中的虚拟路径，一般使用容器名
	Path string
}

// 创建一个 cgroup 管理器
func NewCGroupManager(path string) *CGroupManager {
	return &CGroupManager{Path: path}
}

// 设置 cgroup 的资源限制
func (c *CGroupManager) Set(res *subsystem.ResourceConfig) {
	for _, sub := range subsystem.Subsystems {
		if err := sub.Set(c.Path, res); err != nil {
			logrus.Errorf("set %s err: %v", sub.Name(), err)
		}
	}
}

// 将容器进程加入到各个 subsystem 对应的 cgroup 中
func (c *CGroupManager) Apply(pid int) {
	for _, sub := range subsystem.Subsystems {
		if err := sub.Apply(c.Path, pid); err != nil {
			logrus.Errorf("apply task, err: %v", err)
		}
	}
}

// 删除 cgroup，释放资源限制
func (c *CGroupManager) Destroy() {
	for _, sub := range subsystem.Subsystems {
		if err := sub.Remove(c.Path); err != nil {
			logrus.Errorf("remove %s err: %v", sub.Name(), err)
		}
	}
}
