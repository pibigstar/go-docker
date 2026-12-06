package network

import (
	"net"
	"path/filepath"
	"testing"
)

// 测试网络信息的保存与加载
func TestNetworkDumpAndLoad(t *testing.T) {
	dir := t.TempDir()
	nw := &Network{
		Name:    "test-network",
		IpRange: &net.IPNet{IP: net.ParseIP("192.168.0.1").To4(), Mask: net.CIDRMask(24, 32)},
		Driver:  "bridge",
	}
	if err := nw.dump(dir); err != nil {
		t.Fatalf("dump network, err: %v", err)
	}

	loaded := &Network{}
	if err := loaded.load(filepath.Join(dir, nw.Name)); err != nil {
		t.Fatalf("load network, err: %v", err)
	}
	if loaded.Name != nw.Name || loaded.Driver != nw.Driver || loaded.IpRange.String() != nw.IpRange.String() {
		t.Fatalf("network mismatch, got: %+v", loaded)
	}
}
