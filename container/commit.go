package container

import (
	"fmt"
	"os/exec"
	"path"

	"github.com/sirupsen/logrus"

	"go-docker/common"
)

// 将容器导出为镜像
// 镜像文件默认保存在 /root/容器名.tar 中
func CommitContainer(containerName, imagePath string) error {
	if imagePath == "" {
		imagePath = common.RootPath
	}
	imageTar := path.Join(imagePath, fmt.Sprintf("%s.tar", containerName))
	mntPath := path.Join(common.MntPath, containerName)
	if _, err := exec.Command("tar", "-czf", imageTar, "-C", mntPath, ".").CombinedOutput(); err != nil {
		logrus.Errorf("tar container image, file name: %s, err: %v", imageTar, err)
		return err
	}
	return nil
}
