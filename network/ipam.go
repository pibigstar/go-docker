package network

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net"
	"os"
	"path"
	"strings"

	"github.com/sirupsen/logrus"

	"go-docker/common"
)

// 单个网段最多支持 2^24 个地址，避免网段过大时占用过多内存
const maxSubnetBits = 24

// 网络IP地址的分配与释放
type IPAM struct {
	SubnetAllocatorPath string            // 分配信息保存路径
	Subnets             map[string]string // key 为网段，value 为地址分配信息
}

var ipAllocator = &IPAM{
	SubnetAllocatorPath: common.DefaultAllocatorPath,
}

// 从文件里加载对象信息
func (ipam *IPAM) load() error {
	if _, err := os.Stat(ipam.SubnetAllocatorPath); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	bs, err := ioutil.ReadFile(ipam.SubnetAllocatorPath)
	if err != nil {
		return err
	}
	if len(bs) == 0 {
		return nil
	}
	return json.Unmarshal(bs, &ipam.Subnets)
}

// 将对象信息保存到文件里
func (ipam *IPAM) dump() error {
	dir, _ := path.Split(ipam.SubnetAllocatorPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	bs, err := json.Marshal(ipam.Subnets)
	if err != nil {
		return err
	}
	return ioutil.WriteFile(ipam.SubnetAllocatorPath, bs, 0644)
}

// 从指定的subnet网段中分配IP地址
func (ipam *IPAM) Allocate(subnet *net.IPNet) (net.IP, error) {
	if subnet == nil || subnet.IP.To4() == nil {
		return nil, fmt.Errorf("only support ipv4 subnet")
	}

	// 存放网段中地址分配信息的数组
	ipam.Subnets = map[string]string{}
	// 从文件中加载已经分配的网段信息
	if err := ipam.load(); err != nil {
		logrus.Errorf("load ipam info, err: %v", err)
		return nil, err
	}

	// 重新解析网段，忽略传入 IP 中的主机位
	_, subnet, err := net.ParseCIDR(subnet.String())
	if err != nil {
		return nil, err
	}

	one, size := subnet.Mask.Size()
	hostBits := size - one
	if hostBits < 2 || hostBits > maxSubnetBits {
		return nil, fmt.Errorf("invalid subnet: %s", subnet.String())
	}

	subnetKey := subnet.String()
	if _, exist := ipam.Subnets[subnetKey]; !exist {
		// 网段内每个可用 IP 对应一位，0 表示未分配，1 表示已分配
		// 去掉网络号和广播地址，可用地址数为 2^hostBits - 2
		count := 1 << uint8(hostBits)
		ipam.Subnets[subnetKey] = strings.Repeat("0", count-2)
	}

	bits := ipam.Subnets[subnetKey]
	for c := 0; c < len(bits); c++ {
		if bits[c] != '0' {
			continue
		}
		// 可用 IP 从网络号 +1 开始，第 c 个可用 IP 为网络号 + c + 1
		ip := make(net.IP, net.IPv4len)
		copy(ip, subnet.IP.To4())
		addOffset(ip, c+1)

		ipalloc := []byte(bits)
		ipalloc[c] = '1'
		ipam.Subnets[subnetKey] = string(ipalloc)

		if err := ipam.dump(); err != nil {
			logrus.Errorf("allocate ip, dump ipam info, err: %v", err)
			return nil, err
		}
		return ip, nil
	}

	return nil, fmt.Errorf("no available ip in subnet %s", subnetKey)
}

// 从指定的subnet网段中释放指定的IP地址
func (ipam *IPAM) Release(subnet *net.IPNet, ipaddr *net.IP) error {
	if subnet == nil || ipaddr == nil {
		return fmt.Errorf("subnet or ip is nil")
	}

	ipam.Subnets = map[string]string{}
	if err := ipam.load(); err != nil {
		logrus.Errorf("load ipam info, err: %v", err)
		return err
	}

	_, subnet, err := net.ParseCIDR(subnet.String())
	if err != nil {
		return err
	}

	subnetKey := subnet.String()
	bits, exist := ipam.Subnets[subnetKey]
	if !exist {
		return fmt.Errorf("subnet %s not found", subnetKey)
	}

	// 计算 IP 在网段中的偏移，可用 IP 从网络号 +1 开始
	offset := ipOffset(subnet.IP.To4(), ipaddr.To4()) - 1
	if offset < 0 || offset >= len(bits) {
		return fmt.Errorf("ip %s not in subnet %s", ipaddr.String(), subnetKey)
	}
	if bits[offset] == '0' {
		return fmt.Errorf("ip %s is not allocated", ipaddr.String())
	}

	ipalloc := []byte(bits)
	ipalloc[offset] = '0'
	ipam.Subnets[subnetKey] = string(ipalloc)

	if err := ipam.dump(); err != nil {
		logrus.Errorf("release ip, dump ipam info, err: %v", err)
		return err
	}
	return nil
}

// 将 IP 按大端字节序加上 offset
func addOffset(ip net.IP, offset int) {
	for i := len(ip) - 1; i >= 0 && offset > 0; i-- {
		sum := int(ip[i]) + offset
		ip[i] = byte(sum)
		offset = sum >> 8
	}
}

// 计算 ip 相对网络号的偏移
func ipOffset(base, ip net.IP) int {
	if base == nil || ip == nil {
		return -1
	}
	var baseValue, ipValue uint32
	for i := 0; i < 4; i++ {
		baseValue = baseValue<<8 | uint32(base[i])
		ipValue = ipValue<<8 | uint32(ip[i])
	}
	if ipValue < baseValue {
		return -1
	}
	return int(ipValue - baseValue)
}
