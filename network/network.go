package network

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/sirupsen/logrus"
	"github.com/vishvananda/netlink"
	"github.com/vishvananda/netns"

	"go-docker/common"
	"go-docker/container"
)

var (
	// 网络驱动集合，key 为驱动名
	drivers = map[string]NetworkDriver{}
	// 已创建的网络集合，key 为网络名
	networks = map[string]*Network{}
)

// 网络
type Network struct {
	Name    string     // 网络名
	IpRange *net.IPNet // 网络的 IP 网段
	Driver  string     // 网络驱动名
}

// 网络端点
type Endpoint struct {
	ID          string           `json:"id"`  // 端点ID
	Device      netlink.Veth     `json:"dev"` // 端点网络设备
	IPAddress   net.IP           `json:"ip"`  // 端点IP地址
	MacAddress  net.HardwareAddr `json:"mac"` // 端点MAC地址
	Network     *Network         // 端点所属网络
	PortMapping []string         // 端口映射
}

// 网络驱动接口
type NetworkDriver interface {
	// 驱动名
	Name() string
	// 创建网络
	Create(subnet string, name string) (*Network, error)
	// 删除网络
	Delete(network Network) error
	// 连接容器网络端点到网络
	Connect(network *Network, endpoint *Endpoint) error
	// 从网络上移除容器网络端点
	Disconnect(network Network, endpoint *Endpoint) error
}

// 将网络信息保存到文件
func (nw *Network) dump(dumpPath string) error {
	if err := os.MkdirAll(dumpPath, 0755); err != nil {
		return err
	}

	nwPath := path.Join(dumpPath, nw.Name)
	nwFile, err := os.OpenFile(nwPath, os.O_TRUNC|os.O_WRONLY|os.O_CREATE, 0644)
	if err != nil {
		logrus.Errorf("open network file, path: %s, err: %v", nwPath, err)
		return err
	}
	defer nwFile.Close()

	nwJson, err := json.Marshal(nw)
	if err != nil {
		logrus.Errorf("marshal network info, err: %v", err)
		return err
	}
	if _, err = nwFile.Write(nwJson); err != nil {
		logrus.Errorf("write network file, error: %v", err)
		return err
	}
	return nil
}

// 删除网络信息文件
func (nw *Network) remove(dumpPath string) error {
	nwPath := path.Join(dumpPath, nw.Name)
	if _, err := os.Stat(nwPath); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return os.Remove(nwPath)
}

// 从文件中加载网络信息
func (nw *Network) load(dumpPath string) error {
	nwConfigFile, err := os.Open(dumpPath)
	if err != nil {
		return err
	}
	defer nwConfigFile.Close()

	bs, err := ioutil.ReadAll(nwConfigFile)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(bs, nw); err != nil {
		logrus.Errorf("json unmarshal nw info, err: %v", err)
		return err
	}
	return nil
}

// 初始化网络驱动
func Init() error {
	var bridgeDriver = BridgeNetworkDriver{}
	drivers[bridgeDriver.Name()] = &bridgeDriver
	networks = map[string]*Network{}

	if err := os.MkdirAll(common.DefaultNetworkPath, 0755); err != nil {
		return err
	}
	// 递归遍历目录，加载已创建的网络
	if err := filepath.Walk(common.DefaultNetworkPath, func(nwPath string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		nw := &Network{}
		if err := nw.load(nwPath); err != nil {
			logrus.Errorf("load network, path: %s, err: %v", nwPath, err)
			return nil
		}
		networks[nw.Name] = nw
		return nil
	}); err != nil {
		logrus.Errorf("file path walk, err: %v", err)
		return err
	}
	logrus.Debugf("networks: %v", networks)

	return nil
}

// 创建网络
func CreateNetwork(driver, subnet, name string) error {
	_, ipNet, err := net.ParseCIDR(subnet)
	if err != nil {
		logrus.Errorf("parse cidr, err: %v", err)
		return err
	}
	// 查找网络驱动
	networkDriver, ok := drivers[driver]
	if !ok {
		return fmt.Errorf("no such network driver: %s", driver)
	}

	// 为网络分配网关 IP 地址
	gatewayIP, err := ipAllocator.Allocate(ipNet)
	if err != nil {
		logrus.Errorf("allocate gateway ip, err: %v", err)
		return err
	}
	ipNet.IP = gatewayIP

	// 创建网络
	nw, err := networkDriver.Create(ipNet.String(), name)
	if err != nil {
		return err
	}

	// 将网络对象保存到文件中
	if err = nw.dump(common.DefaultNetworkPath); err != nil {
		logrus.Errorf("dump network, err: %v", err)
		return err
	}
	return nil
}

// 连接网络
func Connect(networkName string, containerInfo *container.ContainerInfo) error {
	network, ok := networks[networkName]
	if !ok {
		return fmt.Errorf("no such network: %s", networkName)
	}
	networkDriver, ok := drivers[network.Driver]
	if !ok {
		return fmt.Errorf("no such network driver: %s", network.Driver)
	}

	// 分配容器IP地址
	ip, err := ipAllocator.Allocate(network.IpRange)
	if err != nil {
		return err
	}

	// 创建网络端点
	ep := &Endpoint{
		ID:          fmt.Sprintf("%s-%s", containerInfo.Id, networkName),
		IPAddress:   ip,
		Network:     network,
		PortMapping: containerInfo.PortMapping,
	}
	// 调用网络驱动挂载和配置网络端点
	if err = networkDriver.Connect(network, ep); err != nil {
		return err
	}
	// 给容器的namespace配置容器网络设备IP地址
	if err = configEndpointIpAddressAndRoute(ep, containerInfo); err != nil {
		return err
	}

	// 配置端口映射
	if err = configPortMapping(ep); err != nil {
		logrus.Errorf("config port mapping, err: %v", err)
		return err
	}
	return nil
}

// 给容器的namespace配置容器网络设备IP地址
func configEndpointIpAddressAndRoute(ep *Endpoint, cinfo *container.ContainerInfo) error {
	peerLink, err := netlink.LinkByName(ep.Device.PeerName)
	if err != nil {
		logrus.Errorf("fail config endpoint: %v", err)
		return err
	}
	// 进入容器的网络 namespace，函数执行完成后恢复
	restoreNetns, err := enterContainerNetns(&peerLink, cinfo)
	if err != nil {
		return err
	}
	defer restoreNetns()

	interfaceIP := *ep.Network.IpRange
	interfaceIP.IP = ep.IPAddress

	if err = setInterfaceIP(ep.Device.PeerName, interfaceIP.String()); err != nil {
		return fmt.Errorf("%v,%s", ep.Network, err)
	}

	if err = setInterfaceUP(ep.Device.PeerName); err != nil {
		return err
	}

	if err = setInterfaceUP("lo"); err != nil {
		return err
	}

	_, cidr, _ := net.ParseCIDR("0.0.0.0/0")

	defaultRoute := &netlink.Route{
		LinkIndex: peerLink.Attrs().Index,
		Gw:        ep.Network.IpRange.IP,
		Dst:       cidr,
	}

	if err = netlink.RouteAdd(defaultRoute); err != nil {
		return err
	}

	return nil
}

// 进入容器的网络 namespace，返回一个恢复原 namespace 的函数
func enterContainerNetns(enLink *netlink.Link, cinfo *container.ContainerInfo) (func(), error) {
	f, err := os.OpenFile(fmt.Sprintf("/proc/%s/ns/net", cinfo.Pid), os.O_RDONLY, 0)
	if err != nil {
		logrus.Errorf("get container net namespace, err: %v", err)
		return nil, err
	}

	nsFD := f.Fd()
	runtime.LockOSThread()

	// 修改veth peer 另外一端移到容器的namespace中
	if err = netlink.LinkSetNsFd(*enLink, int(nsFD)); err != nil {
		logrus.Errorf("set link netns, err: %v", err)
		f.Close()
		runtime.UnlockOSThread()
		return nil, err
	}

	// 获取当前的网络namespace
	origns, err := netns.Get()
	if err != nil {
		logrus.Errorf("get current netns, err: %v", err)
		f.Close()
		runtime.UnlockOSThread()
		return nil, err
	}

	// 设置当前进程到新的网络namespace，并在函数执行完成之后再恢复到之前的namespace
	if err = netns.Set(netns.NsHandle(nsFD)); err != nil {
		logrus.Errorf("set netns, err: %v", err)
		origns.Close()
		f.Close()
		runtime.UnlockOSThread()
		return nil, err
	}
	return func() {
		_ = netns.Set(origns)
		origns.Close()
		runtime.UnlockOSThread()
		f.Close()
	}, nil
}

// 配置端口映射关系
func configPortMapping(ep *Endpoint) error {
	for _, pm := range ep.PortMapping {
		portMapping := strings.Split(pm, ":")
		if len(portMapping) != 2 {
			logrus.Errorf("port mapping format error, %v", pm)
			continue
		}
		iptablesCmd := fmt.Sprintf("-t nat -A PREROUTING -p tcp -m tcp --dport %s -j DNAT --to-destination %s:%s",
			portMapping[0], ep.IPAddress.String(), portMapping[1])
		cmd := exec.Command("iptables", strings.Split(iptablesCmd, " ")...)
		if output, err := cmd.CombinedOutput(); err != nil {
			logrus.Errorf("iptables output: %s, err: %v", string(output), err)
			continue
		}
	}
	return nil
}

// 遍历网络
func ListNetwork() {
	w := tabwriter.NewWriter(os.Stdout, 12, 1, 3, ' ', 0)
	_, _ = fmt.Fprint(w, "NAME\tIpRange\tDriver\n")
	names := make([]string, 0, len(networks))
	for name := range networks {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		nw := networks[name]
		if nw.IpRange == nil {
			continue
		}
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\n",
			nw.Name,
			nw.IpRange.String(),
			nw.Driver,
		)
	}
	if err := w.Flush(); err != nil {
		logrus.Errorf("flush network list, err: %v", err)
	}
}

// 删除网络
func DeleteNetwork(networkName string) error {
	nw, ok := networks[networkName]
	if !ok {
		return fmt.Errorf("no such network: %s", networkName)
	}
	networkDriver, ok := drivers[nw.Driver]
	if !ok {
		return fmt.Errorf("no such network driver: %s", nw.Driver)
	}

	// 释放网络网关 IP
	if nw.IpRange != nil {
		if err := ipAllocator.Release(nw.IpRange, &nw.IpRange.IP); err != nil {
			return fmt.Errorf("release network gateway ip, err: %v", err)
		}
	}

	if err := networkDriver.Delete(*nw); err != nil {
		return fmt.Errorf("remove network driver, err: %v", err)
	}

	if err := nw.remove(common.DefaultNetworkPath); err != nil {
		return fmt.Errorf("remove network file, err: %v", err)
	}
	delete(networks, networkName)
	return nil
}
