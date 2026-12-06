package container

import (
	"os"
	"path"

	"github.com/sirupsen/logrus"

	"go-docker/cgroups"
	"go-docker/common"
)

// 删除容器
func RemoveContainer(containerName string) {
	info, err := getContainerInfo(containerName)
	if err != nil {
		logrus.Errorf("get container info, err: %v", err)
		return
	}
	// 只能删除停止状态的容器
	if info.Status != common.Stop {
		logrus.Errorf("can't remove running container")
		return
	}

	// 清理容器工作空间：挂载点、读写层与数据卷
	if err := DeleteWorkSpace(containerName, info.Volume); err != nil {
		logrus.Errorf("delete work space, err: %v", err)
	}
	// 清理容器使用的 cgroup
	cgroups.NewCGroupManager(containerName).Destroy()

	// 删除容器信息
	dir := path.Join(common.DefaultContainerInfoPath, containerName)
	if err := os.RemoveAll(dir); err != nil {
		logrus.Errorf("remove container dir: %s, err: %v", dir, err)
		return
	}
}
