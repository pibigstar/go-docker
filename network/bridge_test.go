package network

import (
	"os"
	"testing"

	"github.com/vishvananda/netlink"
)

// 测试创建与删除网桥
func TestBridgeCreate(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("requires root permission")
	}
	d := BridgeNetworkDriver{}
	n, err := d.Create("192.168.0.1/24", "test-bridge")
	if err != nil {
		t.Fatalf("create bridge, err: %v", err)
	}
	if err := d.Delete(*n); err != nil {
		t.Fatalf("delete bridge, err: %v", err)
	}
}

// 测试连接网络端点
func TestBridgeConnect(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("requires root permission")
	}
	d := BridgeNetworkDriver{}
	n, err := d.Create("192.168.0.1/24", "test-bridge")
	if err != nil {
		t.Fatalf("create bridge, err: %v", err)
	}
	defer d.Delete(*n)

	ep := Endpoint{
		ID:      "test-container",
		Network: n,
	}
	if err := d.Connect(n, &ep); err != nil {
		t.Fatalf("connect bridge, err: %v", err)
	}
	if err := netlink.LinkDel(&ep.Device); err != nil {
		t.Logf("delete endpoint device, err: %v", err)
	}
}
