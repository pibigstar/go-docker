package network

import (
	"fmt"
	"net"
	"os/exec"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/vishvananda/netlink"
)

// 桥接驱动
type BridgeNetworkDriver struct {
}

// 返回驱动名
func (d *BridgeNetworkDriver) Name() string {
	return "bridge"
}

// 创建网络
func (d *BridgeNetworkDriver) Create(subnet string, name string) (*Network, error) {
	ip, ipRange, err := net.ParseCIDR(subnet)
	if err != nil {
		logrus.Errorf("parse subnet: %s, err: %v", subnet, err)
		return nil, err
	}
	ipRange.IP = ip
	n := &Network{
		Name:    name,
		IpRange: ipRange,
		Driver:  d.Name(),
	}
	if err := d.initBridge(n); err != nil {
		logrus.Errorf("init bridge, err: %v", err)
		return nil, err
	}

	return n, nil
}

// 删除网络
func (d *BridgeNetworkDriver) Delete(network Network) error {
	return d.deleteBridge(&network)
}

// 连接容器网络端点到网络
func (d *BridgeNetworkDriver) Connect(network *Network, endpoint *Endpoint) error {
	bridgeName := network.Name
	br, err := netlink.LinkByName(bridgeName)
	if err != nil {
		return err
	}

	if len(endpoint.ID) < 5 {
		return fmt.Errorf("endpoint id is too short: %s", endpoint.ID)
	}
	la := netlink.NewLinkAttrs()
	la.Name = endpoint.ID[:5]
	la.MasterIndex = br.Attrs().Index

	endpoint.Device = netlink.Veth{
		LinkAttrs: la,
		PeerName:  "cif-" + endpoint.ID[:5],
	}

	if err = netlink.LinkAdd(&endpoint.Device); err != nil {
		logrus.Errorf("add endpoint device, err: %v", err)
		return err
	}

	if err = netlink.LinkSetUp(&endpoint.Device); err != nil {
		logrus.Errorf("set endpoint device up, err: %v", err)
		return err
	}
	return nil
}

// 从网络上移除容器网络端点
func (d *BridgeNetworkDriver) Disconnect(network Network, endpoint *Endpoint) error {
	// 暂不支持断开网络
	return nil
}

// 初始化网桥
func (d *BridgeNetworkDriver) initBridge(n *Network) error {
	bridgeName := n.Name
	if err := createBridgeInterface(bridgeName); err != nil {
		logrus.Errorf("add bridge: %s, err: %v", bridgeName, err)
		return err
	}

	// 设置网桥 IP
	gatewayIP := *n.IpRange
	gatewayIP.IP = n.IpRange.IP

	if err := setInterfaceIP(bridgeName, gatewayIP.String()); err != nil {
		logrus.Errorf("assigning address: %s on bridge: %s, err: %v", gatewayIP, bridgeName, err)
		return err
	}

	if err := setInterfaceUP(bridgeName); err != nil {
		logrus.Errorf("set bridge up: %s, err: %v", bridgeName, err)
		return err
	}

	// 设置 iptables，让容器可以访问外网
	if err := setupIPTables(bridgeName, n.IpRange); err != nil {
		logrus.Errorf("setting iptables for %s, err: %v", bridgeName, err)
		return err
	}

	return nil
}

// 删除网桥
func (d *BridgeNetworkDriver) deleteBridge(n *Network) error {
	bridgeName := n.Name

	l, err := netlink.LinkByName(bridgeName)
	if err != nil {
		logrus.Errorf("get link with name %s failed: %v", bridgeName, err)
		return err
	}

	if err := netlink.LinkDel(l); err != nil {
		logrus.Errorf("remove bridge interface %s, err: %v", bridgeName, err)
		return err
	}

	return nil
}

// 创建网桥设备，如果已经存在则直接复用
func createBridgeInterface(bridgeName string) error {
	_, err := net.InterfaceByName(bridgeName)
	if err == nil {
		return nil
	}
	if !strings.Contains(err.Error(), "no such network interface") {
		return err
	}

	la := netlink.NewLinkAttrs()
	la.Name = bridgeName

	br := &netlink.Bridge{LinkAttrs: la}
	if err := netlink.LinkAdd(br); err != nil {
		logrus.Errorf("bridge creation failed for bridge %s, err: %v", bridgeName, err)
		return err
	}
	return nil
}

// 启用网络设备
func setInterfaceUP(interfaceName string) error {
	iface, err := netlink.LinkByName(interfaceName)
	if err != nil {
		logrus.Errorf("retrieving a link, err: %v", err)
		return err
	}

	if err := netlink.LinkSetUp(iface); err != nil {
		logrus.Errorf("enabling interface for %s, err: %v", interfaceName, err)
		return err
	}
	return nil
}

// 设置网络设备的 IP 地址
func setInterfaceIP(name string, rawIP string) error {
	retries := 2
	var iface netlink.Link
	var err error
	for i := 0; i < retries; i++ {
		iface, err = netlink.LinkByName(name)
		if err == nil {
			break
		}
		logrus.Debugf("error retrieving new bridge netlink link [ %s ]... retrying", name)
		time.Sleep(2 * time.Second)
	}
	if err != nil {
		logrus.Errorf("abandoning retrieving the new bridge link from netlink, Run [ ip link ] to troubleshoot the error: %v", err)
		return err
	}
	ipNet, err := netlink.ParseIPNet(rawIP)
	if err != nil {
		return err
	}
	addr := &netlink.Addr{IPNet: ipNet, Label: ""}
	return netlink.AddrAdd(iface, addr)
}

// 设置 iptables，让容器可以访问外网
func setupIPTables(bridgeName string, subnet *net.IPNet) error {
	iptablesCmd := fmt.Sprintf("-t nat -A POSTROUTING -s %s ! -o %s -j MASQUERADE", subnet.String(), bridgeName)
	cmd := exec.Command("iptables", strings.Split(iptablesCmd, " ")...)
	if output, err := cmd.CombinedOutput(); err != nil {
		logrus.Errorf("iptables output: %s, err: %v", string(output), err)
		return err
	}
	return nil
}
