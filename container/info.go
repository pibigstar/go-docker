package container

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"math/rand"
	"os"
	"path"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/sirupsen/logrus"

	"go-docker/common"
)

// 容器信息
type ContainerInfo struct {
	Pid         string   `json:"pid"`         // 容器的init进程在宿主机上的PID
	Id          string   `json:"id"`          // 容器ID
	Command     string   `json:"command"`     // 容器内init进程的运行命令
	Name        string   `json:"name"`        // 容器名
	CreateTime  string   `json:"createTime"`  // 容器创建时间
	Status      string   `json:"status"`      // 容器状态
	Volume      string   `json:"volume"`      // 容器的数据卷
	PortMapping []string `json:"portmapping"` // 容器的端口映射
}

// 记录容器信息
// 容器信息保存在 /var/run/go-docker/容器名/config.json 中
func RecordContainerInfo(containerPID int, cmdArray []string, containerName, containerID, volume string, ports []string) error {
	info := &ContainerInfo{
		Pid:         strconv.Itoa(containerPID),
		Id:          containerID,
		Command:     strings.Join(cmdArray, " "),
		Name:        containerName,
		CreateTime:  time.Now().Format("2006-01-02 15:04:05"),
		Status:      common.Running,
		Volume:      volume,
		PortMapping: ports,
	}

	// 创建容器信息目录
	dir := path.Join(common.DefaultContainerInfoPath, containerName)
	if err := os.MkdirAll(dir, 0755); err != nil {
		logrus.Errorf("mkdir container dir: %s, err: %v", dir, err)
		return err
	}

	// 将容器信息写入 config.json
	fileName := path.Join(dir, common.ContainerInfoFileName)
	file, err := os.Create(fileName)
	if err != nil {
		logrus.Errorf("create config.json, fileName: %s, err: %v", fileName, err)
		return err
	}
	defer file.Close()

	bs, err := json.Marshal(info)
	if err != nil {
		logrus.Errorf("marshal container info, err: %v", err)
		return err
	}
	if _, err = file.Write(bs); err != nil {
		logrus.Errorf("write config.json, fileName: %s, err: %v", fileName, err)
		return err
	}
	return nil
}

// 随机生成 n 位数字的容器ID
func GenContainerID(n int) string {
	letterBytes := "0123456789"
	rand.Seed(time.Now().UnixNano())
	b := make([]byte, n)
	for i := range b {
		b[i] = letterBytes[rand.Intn(len(letterBytes))]
	}
	return string(b)
}

// 更新容器信息
func saveContainerInfo(containerName string, info *ContainerInfo) error {
	bs, err := json.Marshal(info)
	if err != nil {
		logrus.Errorf("marshal container info, err: %v", err)
		return err
	}
	fileName := path.Join(common.DefaultContainerInfoPath, containerName, common.ContainerInfoFileName)
	if err := ioutil.WriteFile(fileName, bs, 0644); err != nil {
		logrus.Errorf("write container config.json, fileName: %s, err: %v", fileName, err)
		return err
	}
	return nil
}

// 删除容器信息
func DeleteContainerInfo(containerName string) {
	dir := path.Join(common.DefaultContainerInfoPath, containerName)
	if err := os.RemoveAll(dir); err != nil {
		logrus.Errorf("remove container info, dir: %s, err: %v", dir, err)
	}
}

// 查看容器列表
func ListContainerInfo() {
	files, err := ioutil.ReadDir(common.DefaultContainerInfoPath)
	if err != nil {
		if os.IsNotExist(err) {
			logrus.Infof("no container found")
			return
		}
		logrus.Errorf("read info dir, err: %v", err)
		return
	}

	var infos []*ContainerInfo
	for _, file := range files {
		// 跳过非容器目录
		if !file.IsDir() {
			continue
		}
		info, err := getContainerInfo(file.Name())
		if err != nil {
			logrus.Errorf("get container info, name: %s, err: %v", file.Name(), err)
			continue
		}
		infos = append(infos, info)
	}

	// 打印
	w := tabwriter.NewWriter(os.Stdout, 12, 1, 2, ' ', 0)
	_, _ = fmt.Fprint(w, "ID\tNAME\tPID\tSTATUS\tCOMMAND\tCREATED\n")
	for _, info := range infos {
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t\n", info.Id, info.Name, info.Pid, info.Status, info.Command, info.CreateTime)
	}

	// 刷新标准输出流缓存区，将容器列表打印出来
	if err := w.Flush(); err != nil {
		logrus.Errorf("flush info, err: %v", err)
	}
}

// 根据容器名读取容器信息
func getContainerInfo(containerName string) (*ContainerInfo, error) {
	filePath := path.Join(common.DefaultContainerInfoPath, containerName, common.ContainerInfoFileName)
	bs, err := ioutil.ReadFile(filePath)
	if err != nil {
		logrus.Errorf("read file, path: %s, err: %v", filePath, err)
		return nil, err
	}
	info := &ContainerInfo{}
	err = json.Unmarshal(bs, info)
	return info, err
}
