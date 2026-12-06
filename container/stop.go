package container

import (
	"strconv"
	"syscall"
	"time"

	"github.com/sirupsen/logrus"

	"go-docker/cgroups"
	"go-docker/common"
)

// 停止容器，修改容器状态
func StopContainer(containerName string) {
	info, err := getContainerInfo(containerName)
	if err != nil {
		logrus.Errorf("get container info, err: %v", err)
		return
	}
	if info.Pid == "" {
		return
	}

	pid, err := strconv.Atoi(info.Pid)
	if err != nil {
		logrus.Errorf("parse container pid, pid: %s, err: %v", info.Pid, err)
		return
	}
	// 杀死容器 init 进程
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		logrus.Errorf("stop container, pid: %d, err: %v", pid, err)
		return
	}
	// 等待进程退出，避免进程还未退出就清理 cgroup
	for i := 0; i < 20; i++ {
		if err := syscall.Kill(pid, 0); err != nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	// 修改容器状态
	info.Status = common.Stop
	info.Pid = ""
	if err := saveContainerInfo(containerName, info); err != nil {
		logrus.Errorf("save container info, err: %v", err)
	}

	// 容器停止后清理 cgroup
	cgroups.NewCGroupManager(containerName).Destroy()
}
