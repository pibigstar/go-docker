package container

import (
	"fmt"
	"io/ioutil"
	"os"
	"os/exec"
	"strings"

	"github.com/sirupsen/logrus"

	"go-docker/common"
)

// 重新进入容器
// 通过设置环境变量的方式，让 C 语言写的程序真正执行
// 通过 setns 的系统调用，重新进入到指定 PID 的 namespace 中
func ExecContainer(containerName string, cmdArray []string) {
	info, err := getContainerInfo(containerName)
	if err != nil {
		logrus.Errorf("get container info, name: %s, err: %v", containerName, err)
		return
	}
	cmd := exec.Command("/proc/self/exe", "exec")
	cmd.Stdout = os.Stdout
	cmd.Stdin = os.Stdin
	cmd.Stderr = os.Stderr

	// 保存容器 init 进程的 PID 和要执行的命令，供 nsenter 使用
	if err := os.Setenv(common.EnvExecPid, info.Pid); err != nil {
		logrus.Errorf("set env %s, err: %v", common.EnvExecPid, err)
		return
	}
	if err := os.Setenv(common.EnvExecCmd, strings.Join(cmdArray, " ")); err != nil {
		logrus.Errorf("set env %s, err: %v", common.EnvExecCmd, err)
		return
	}

	// 设置环境变量，继承容器内的环境变量
	envs := getEnvsByPid(info.Pid)
	cmd.Env = append(os.Environ(), envs...)

	if err := cmd.Run(); err != nil {
		logrus.Errorf("exec cmd run, err: %v", err)
	}
}

// 根据 PID 读取容器进程的环境变量
func getEnvsByPid(pid string) []string {
	envFilePath := fmt.Sprintf("/proc/%s/environ", pid)
	file, err := os.Open(envFilePath)
	if err != nil {
		logrus.Errorf("open env file, path: %s, err: %v", envFilePath, err)
		return nil
	}
	defer file.Close()

	bs, err := ioutil.ReadAll(file)
	if err != nil {
		logrus.Errorf("read env file, err: %v", err)
		return nil
	}

	var envs []string
	for _, env := range strings.Split(string(bs), "\u0000") {
		if env != "" {
			envs = append(envs, env)
		}
	}
	return envs
}
