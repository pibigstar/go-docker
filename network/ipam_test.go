package network

import (
	"net"
	"path/filepath"
	"testing"
)

// 测试 IP 的分配与释放
func TestAllocateAndRelease(t *testing.T) {
	ipam := &IPAM{
		SubnetAllocatorPath: filepath.Join(t.TempDir(), "subnet.json"),
	}
	_, ipNet, err := net.ParseCIDR("192.168.0.0/24")
	if err != nil {
		t.Fatalf("parse cidr, err: %v", err)
	}

	// 第一个地址作为网关
	ip1, err := ipam.Allocate(ipNet)
	if err != nil {
		t.Fatalf("allocate ip, err: %v", err)
	}
	if ip1.String() != "192.168.0.1" {
		t.Fatalf("expect 192.168.0.1, got %s", ip1)
	}

	ip2, err := ipam.Allocate(ipNet)
	if err != nil {
		t.Fatalf("allocate ip, err: %v", err)
	}
	if ip2.String() != "192.168.0.2" {
		t.Fatalf("expect 192.168.0.2, got %s", ip2)
	}

	// 释放后再次分配，应该复用刚释放的地址
	if err := ipam.Release(ipNet, &ip1); err != nil {
		t.Fatalf("release ip, err: %v", err)
	}
	ip3, err := ipam.Allocate(ipNet)
	if err != nil {
		t.Fatalf("allocate ip, err: %v", err)
	}
	if ip3.String() != "192.168.0.1" {
		t.Fatalf("expect 192.168.0.1, got %s", ip3)
	}
}

// 测试网段地址分配完的情况
func TestAllocateNoAvailableIP(t *testing.T) {
	ipam := &IPAM{
		SubnetAllocatorPath: filepath.Join(t.TempDir(), "subnet.json"),
	}
	_, ipNet, err := net.ParseCIDR("192.168.0.0/30")
	if err != nil {
		t.Fatalf("parse cidr, err: %v", err)
	}

	for i := 0; i < 2; i++ {
		if _, err := ipam.Allocate(ipNet); err != nil {
			t.Fatalf("allocate ip, err: %v", err)
		}
	}
	if _, err := ipam.Allocate(ipNet); err == nil {
		t.Fatalf("expect no available ip error")
	}
}
