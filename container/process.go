package container

import (
	"os"
	"os/exec"
	"path"
	"syscall"

	"github.com/sirupsen/logrus"

	"go-docker/common"
)

// 创建一个会隔离namespace进程的Command
// 容器进程通过调用 /proc/self/exe init 启动，也就是执行 initCommand
func NewParentProcess(tty bool, volume, containerName, imageName string, envs []string) (*exec.Cmd, *os.File, error) {
	readPipe, writePipe, err := os.Pipe()
	if err != nil {
		logrus.Errorf("create pipe, err: %v", err)
		return nil, nil, err
	}
	cmd := exec.Command("/proc/self/exe", "init")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags: syscall.CLONE_NEWUTS | syscall.CLONE_NEWPID | syscall.CLONE_NEWNS |
			syscall.CLONE_NEWNET | syscall.CLONE_NEWIPC,
	}
	if tty {
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
	} else {
		// 把日志输出到文件里
		logDir := path.Join(common.DefaultContainerInfoPath, containerName)
		if err := os.MkdirAll(logDir, 0755); err != nil {
			logrus.Errorf("mkdir container log, err: %v", err)
			return nil, nil, err
		}
		logFileName := path.Join(logDir, common.ContainerLogFileName)
		file, err := os.Create(logFileName)
		if err != nil {
			logrus.Errorf("create log file, err: %v", err)
			return nil, nil, err
		}
		cmd.Stdout = file
		cmd.Stderr = file
	}
	// 设置额外文件句柄，用于将容器启动命令传递给 init 进程
	cmd.ExtraFiles = []*os.File{
		readPipe,
	}
	// 设置环境变量
	cmd.Env = append(os.Environ(), envs...)
	if err := NewWorkSpace(volume, containerName, imageName); err != nil {
		logrus.Errorf("new work space, err: %v", err)
		return nil, nil, err
	}
	// 指定容器初始化后的工作目录，也就是容器根文件系统的挂载点
	cmd.Dir = path.Join(common.MntPath, containerName)
	return cmd, writePipe, nil
}
