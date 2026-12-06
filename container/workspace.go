package container

import (
	"fmt"
	"io/ioutil"
	"os"
	"os/exec"
	"path"
	"strings"

	"github.com/sirupsen/logrus"

	"go-docker/common"
)

// 创建容器运行时目录
func NewWorkSpace(volume, containerName, imageName string) error {
	// 1. 创建只读层
	if err := createReadOnlyLayer(imageName); err != nil {
		logrus.Errorf("create read only layer, err: %v", err)
		return err
	}
	// 2. 创建读写层
	if err := createWriteLayer(containerName); err != nil {
		logrus.Errorf("create write layer, err: %v", err)
		return err
	}
	// 3. 创建挂载点，将只读层和读写层挂载到指定位置
	if err := CreateMountPoint(containerName, imageName); err != nil {
		logrus.Errorf("create mount point, err: %v", err)
		return err
	}
	// 4. 设置宿主机与容器文件映射
	if err := mountVolume(containerName, volume); err != nil {
		logrus.Errorf("mount volume, err: %v", err)
		return err
	}
	return nil
}

// 根据镜像创建只读层
func createReadOnlyLayer(imageName string) error {
	imagePath := path.Join(common.RootPath, imageName)
	// 镜像目录已存在且不为空，说明之前已经解压过，直接复用
	if entries, err := ioutil.ReadDir(imagePath); err == nil && len(entries) > 0 {
		return nil
	}
	if err := os.MkdirAll(imagePath, 0755); err != nil {
		logrus.Errorf("mkdir image path, err: %v", err)
		return err
	}
	// 解压 /root/imageName.tar 到镜像目录
	imageTarPath := path.Join(common.RootPath, fmt.Sprintf("%s.tar", imageName))
	if _, err := exec.Command("tar", "-xf", imageTarPath, "-C", imagePath).CombinedOutput(); err != nil {
		logrus.Errorf("tar image tar, path: %s, err: %v", imageTarPath, err)
		return err
	}
	return nil
}

// 创建读写层
func createWriteLayer(containerName string) error {
	writeLayerPath := path.Join(common.RootPath, common.WriteLayer, containerName)
	if err := os.MkdirAll(writeLayerPath, 0755); err != nil {
		logrus.Errorf("mkdir write layer, err: %v", err)
		return err
	}
	return nil
}

// 创建容器挂载点，将只读层与读写层联合挂载到 /root/mnt/容器名
func CreateMountPoint(containerName, imageName string) error {
	mntPath := path.Join(common.MntPath, containerName)
	if err := os.MkdirAll(mntPath, 0755); err != nil {
		logrus.Errorf("mkdir mnt path, err: %v", err)
		return err
	}

	// 将宿主机上关于容器的读写层和只读层挂载到 /root/mnt/容器名 里
	writeLayerPath := path.Join(common.RootPath, common.WriteLayer, containerName)
	imagePath := path.Join(common.RootPath, imageName)
	dirs := fmt.Sprintf("dirs=%s:%s", writeLayerPath, imagePath)
	cmd := exec.Command("mount", "-t", "aufs", "-o", dirs, "none", mntPath)
	if output, err := cmd.CombinedOutput(); err != nil {
		logrus.Errorf("mount aufs, mnt path: %s, output: %s, err: %v", mntPath, string(output), err)
		return err
	}
	return nil
}

// 设置宿主机与容器的文件映射
func mountVolume(containerName, volume string) error {
	if volume == "" {
		return nil
	}
	volumes := strings.Split(volume, ":")
	if len(volumes) != 2 {
		return fmt.Errorf("volume format error: %s", volume)
	}

	// 创建宿主机中文件路径
	parentPath := volumes[0]
	if err := os.MkdirAll(parentPath, 0755); err != nil {
		logrus.Errorf("mkdir parent path: %s, err: %v", parentPath, err)
		return err
	}

	// 创建容器内挂载点
	containerVolumePath := path.Join(common.MntPath, containerName, volumes[1])
	if err := os.MkdirAll(containerVolumePath, 0755); err != nil {
		logrus.Errorf("mkdir volume path: %s, err: %v", containerVolumePath, err)
		return err
	}

	// 把宿主机文件目录挂载到容器挂载点中
	dirs := fmt.Sprintf("dirs=%s", parentPath)
	cmd := exec.Command("mount", "-t", "aufs", "-o", dirs, "none", containerVolumePath)
	if output, err := cmd.CombinedOutput(); err != nil {
		logrus.Errorf("mount volume, path: %s, output: %s, err: %v", containerVolumePath, string(output), err)
		return err
	}
	return nil
}

// 删除容器工作空间
func DeleteWorkSpace(containerName, volume string) error {
	// 1. 卸载宿主机与容器的文件映射
	deleteVolume(containerName, volume)
	// 2. 卸载容器挂载点
	if err := unMountPoint(containerName); err != nil {
		return err
	}
	// 3. 删除读写层
	return deleteWriteLayer(containerName)
}

// 卸载容器挂载点
func unMountPoint(containerName string) error {
	mntPath := path.Join(common.MntPath, containerName)
	if _, err := os.Stat(mntPath); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if output, err := exec.Command("umount", mntPath).CombinedOutput(); err != nil {
		logrus.Errorf("unmount mnt path: %s, output: %s, err: %v", mntPath, string(output), err)
		return err
	}
	if err := os.RemoveAll(mntPath); err != nil {
		logrus.Errorf("remove mnt path, err: %v", err)
		return err
	}
	return nil
}

// 删除容器读写层
func deleteWriteLayer(containerName string) error {
	writeLayerPath := path.Join(common.RootPath, common.WriteLayer, containerName)
	if err := os.RemoveAll(writeLayerPath); err != nil {
		logrus.Errorf("remove write layer, path: %s, err: %v", writeLayerPath, err)
		return err
	}
	return nil
}

// 卸载宿主机与容器的文件映射
func deleteVolume(containerName, volume string) {
	if volume == "" {
		return
	}
	volumes := strings.Split(volume, ":")
	if len(volumes) != 2 {
		logrus.Errorf("volume format error: %s", volume)
		return
	}
	containerVolumePath := path.Join(common.MntPath, containerName, volumes[1])
	if output, err := exec.Command("umount", containerVolumePath).CombinedOutput(); err != nil {
		logrus.Errorf("unmount container volume path: %s, output: %s, err: %v", containerVolumePath, string(output), err)
	}
}
