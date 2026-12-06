package container

import (
	"fmt"
	"io/ioutil"
	"os"
	"path"

	"github.com/sirupsen/logrus"

	"go-docker/common"
)

// 查看容器内日志信息
func LookContainerLog(containerName string) {
	logFileName := path.Join(common.DefaultContainerInfoPath, containerName, common.ContainerLogFileName)
	bs, err := ioutil.ReadFile(logFileName)
	if err != nil {
		logrus.Errorf("read log file, path: %s, err: %v", logFileName, err)
		return
	}
	_, _ = fmt.Fprint(os.Stdout, string(bs))
}
