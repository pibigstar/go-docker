package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/sirupsen/logrus"

	"go-docker/cgroups"
	"go-docker/cgroups/subsystem"
	"go-docker/container"
	"go-docker/network"
)

// 启动一个容器
func Run(cmdArray []string, tty bool, res *subsystem.ResourceConfig, containerName, imageName, volume, net string, envs, ports []string) error {
	containerID := container.GenContainerID(10)
	if containerName == "" {
		containerName = containerID
	}

	parent, writePipe, err := container.NewParentProcess(tty, volume, containerName, imageName, envs)
	if err != nil {
		return fmt.Errorf("new parent process, err: %v", err)
	}
	if err := parent.Start(); err != nil {
		return fmt.Errorf("parent start failed, err: %v", err)
	}

	// 记录容器信息
	if err := container.RecordContainerInfo(parent.Process.Pid, cmdArray, containerName, containerID, volume, ports); err != nil {
		_ = parent.Process.Kill()
		_ = container.DeleteWorkSpace(containerName, volume)
		return fmt.Errorf("record container info, err: %v", err)
	}

	// 添加资源限制，cgroup 以容器名区分，避免多个容器共用同一个 cgroup
	cgroupManager := cgroups.NewCGroupManager(containerName)
	cgroupManager.Set(res)
	cgroupManager.Apply(parent.Process.Pid)
	if tty {
		// 前台运行的容器退出后清理 cgroup
		defer cgroupManager.Destroy()
	}

	// 设置网络
	if net != "" {
		// 初始化容器网络
		if err := network.Init(); err != nil {
			logrus.Errorf("network init failed, err: %v", err)
			_ = parent.Process.Kill()
			cgroupManager.Destroy()
			_ = container.DeleteWorkSpace(containerName, volume)
			container.DeleteContainerInfo(containerName)
			return fmt.Errorf("network init, err: %v", err)
		}
		containerInfo := &container.ContainerInfo{
			Id:          containerID,
			Pid:         strconv.Itoa(parent.Process.Pid),
			Name:        containerName,
			PortMapping: ports,
		}
		if err := network.Connect(net, containerInfo); err != nil {
			logrus.Errorf("connect network, err: %v", err)
			_ = parent.Process.Kill()
			cgroupManager.Destroy()
			_ = container.DeleteWorkSpace(containerName, volume)
			container.DeleteContainerInfo(containerName)
			return fmt.Errorf("connect network, err: %v", err)
		}
	}

	// 设置初始化命令
	sendInitCommand(cmdArray, writePipe)

	if tty {
		// 等待父进程结束
		if err := parent.Wait(); err != nil {
			logrus.Errorf("parent wait, err: %v", err)
		}
		// 删除容器工作空间
		if err := container.DeleteWorkSpace(containerName, volume); err != nil {
			logrus.Errorf("delete work space, err: %v", err)
		}
		// 删除容器信息
		container.DeleteContainerInfo(containerName)
	}
	return nil
}

// 将容器启动命令通过管道发送给容器 init 进程
func sendInitCommand(cmdArray []string, writePipe *os.File) {
	command := strings.Join(cmdArray, " ")
	logrus.Infof("command all is %s", command)
	if _, err := writePipe.WriteString(command); err != nil {
		logrus.Errorf("write init command, err: %v", err)
	}
	if err := writePipe.Close(); err != nil {
		logrus.Errorf("close write pipe, err: %v", err)
	}
}
