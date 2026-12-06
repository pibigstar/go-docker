package container

import (
	"fmt"
	"io/ioutil"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/sirupsen/logrus"
)

// 本容器执行的第一个进程
// 使用mount挂载proc文件系统
// 以便后面通过`ps`等系统命令查看当前进程资源的情况
func RunContainerInitProcess() error {
	cmdArray := readUserCommand()
	if len(cmdArray) == 0 || cmdArray[0] == "" {
		return fmt.Errorf("get user command in run container")
	}
	// 挂载 proc、tmpfs 等文件系统
	if err := setUpMount(); err != nil {
		logrus.Errorf("set up mount, err: %v", err)
		return err
	}

	// 在系统环境 PATH 中寻找命令的绝对路径
	path, err := exec.LookPath(cmdArray[0])
	if err != nil {
		path = cmdArray[0]
	}

	return syscall.Exec(path, cmdArray[0:], os.Environ())
}

// 从管道中读取容器启动命令
func readUserCommand() []string {
	// 指 index 为 3 的文件描述符，
	// 也就是 cmd.ExtraFiles 中我们传递过来的 readPipe
	pipe := os.NewFile(uintptr(3), "pipe")
	if pipe == nil {
		logrus.Errorf("new file from pipe failed")
		return nil
	}
	defer pipe.Close()

	bs, err := ioutil.ReadAll(pipe)
	if err != nil {
		logrus.Errorf("read pipe, err: %v", err)
		return nil
	}
	return strings.Split(string(bs), " ")
}

// 挂载容器所需的文件系统
func setUpMount() error {
	if err := pivotRoot(); err != nil {
		logrus.Errorf("pivot root, err: %v", err)
		return err
	}

	// systemd 加入 linux 之后，mount namespace 就变成 shared by default，
	// 所以必须显式声明这个新的 mount namespace 是独立的
	if err := syscall.Mount("", "/", "", syscall.MS_PRIVATE|syscall.MS_REC, ""); err != nil {
		return err
	}
	// mount proc
	defaultMountFlags := syscall.MS_NOEXEC | syscall.MS_NOSUID | syscall.MS_NODEV
	if err := syscall.Mount("proc", "/proc", "proc", uintptr(defaultMountFlags), ""); err != nil {
		logrus.Errorf("mount proc, err: %v", err)
		return err
	}
	// mount tmpfs, tmpfs 是一种基于内存的文件系统
	if err := syscall.Mount("tmpfs", "/dev", "tmpfs", syscall.MS_NOSUID|syscall.MS_STRICTATIME, "mode=755"); err != nil {
		logrus.Errorf("mount tmpfs, err: %v", err)
		return err
	}

	return nil
}

// 改变当前 root 的文件系统
func pivotRoot() error {
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	logrus.Infof("current location is %s", root)

	// systemd 加入 linux 之后，mount namespace 就变成 shared by default，
	// 所以必须显式声明这个新的 mount namespace 是独立的
	if err := syscall.Mount("", "/", "", syscall.MS_PRIVATE|syscall.MS_REC, ""); err != nil {
		return err
	}
	// 为了使当前 root 的老 root 和新 root 不在同一个文件系统下，我们把 root 重新 mount 了一次
	// bind mount 是把相同的内容换了一个挂载点的挂载方法
	if err := syscall.Mount(root, root, "bind", syscall.MS_BIND|syscall.MS_REC, ""); err != nil {
		return fmt.Errorf("mount rootfs to itself, err: %v", err)
	}
	// 创建 rootfs/.pivot_root 存储 old_root
	pivotDir := filepath.Join(root, ".pivot_root")
	if err := os.Mkdir(pivotDir, 0755); err != nil && !os.IsExist(err) {
		return err
	}
	// pivot_root 到新的 rootfs，现在老的 old_root 是挂载在 rootfs/.pivot_root
	// 挂载点现在依然可以在 mount 命令中看到
	if err := syscall.PivotRoot(root, pivotDir); err != nil {
		return fmt.Errorf("pivot_root, err: %v", err)
	}
	// 修改当前的工作目录到根目录
	if err := syscall.Chdir("/"); err != nil {
		return fmt.Errorf("chdir /, err: %v", err)
	}

	pivotDir = filepath.Join("/", ".pivot_root")
	// unmount rootfs/.pivot_root
	if err := syscall.Unmount(pivotDir, syscall.MNT_DETACH); err != nil {
		return fmt.Errorf("unmount pivot_root dir, err: %v", err)
	}
	// 删除临时文件夹
	return os.Remove(pivotDir)
}
