//go:build !windows

package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// linuxDerpSource 从本机内核取中继流量。
//
// 取数路径：找到 headscale 进程 → 扫它的 /proc/<pid>/fd → 对每个 socket
// 用 pidfd_getfd 借一个本进程里的 fd 副本 → getsockopt(TCP_INFO) 读这条
// 连接的累计收发字节 → getpeername 取对端地址。
//
// 为什么非要借 fd：getsockopt 要一个可用的 fd，而直接 open("/proc/<pid>/fd/N")
// 对 socket 会返回 ENXIO——内核不允许这样重开别人的套接字（实测过）。
// pidfd_getfd（Linux 5.6+）是唯一能拿到「别人 socket 的可用 fd」的办法，
// 它要求调用方有 CAP_SYS_PTRACE：管理界面以 root 跑，满足条件。
//
// 只统计本地端口落在监听端口集合里的连接。headscale 主动向外发起的连接
// （拉 DERP 地图等）用的是临时端口，天然被排除；API 与内置 DERP 共用
// listen_addr 那个端口，所以统计的是该端口上的全部流量。
type linuxDerpSource struct {
	hs *HSClient

	mu      sync.Mutex
	pid     int
	pidAt   time.Time
	ports   []int
	portsAt time.Time
}

const (
	// derpPIDTTL 是进程 PID 的缓存时长。
	//
	// 进程一般不会变，但 headscale 重启后会换 PID——缓存过期后自然重查，
	// 中间那 30 秒的旧 PID 查不到 fd 就当采不到数据，不会算错。
	derpPIDTTL = 30 * time.Second
	// derpPortTTL 是监听端口的缓存时长。配置改了之后最多半分钟生效。
	derpPortTTL = 30 * time.Second
)

// newDerpSource 返回当前平台的数据源。
func newDerpSource(hs *HSClient) derpSource { return &linuxDerpSource{hs: hs} }

func (s *linuxDerpSource) Info() derpSourceInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	return derpSourceInfo{PID: s.pid, Ports: append([]int{}, s.ports...)}
}

func (s *linuxDerpSource) Collect() ([]derpSample, error) {
	ports, err := s.watchPorts()
	if err != nil {
		return nil, err
	}
	pid, err := s.headscalePID(ports)
	if err != nil {
		return nil, err
	}
	return scanProcessSockets(pid, ports)
}

// watchPorts 从 headscale 配置里取主监听端口。
//
// 那就是 API 与内置 DERP 共用的那个端口：中继流量绝大部分都走它。
func (s *linuxDerpSource) watchPorts() ([]int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ports != nil && time.Since(s.portsAt) < derpPortTTL {
		return s.ports, nil
	}
	if s.hs == nil {
		return nil, errors.New("没有 headscale 配置可用")
	}
	text, err := s.hs.ReadConfigText()
	if err != nil {
		return nil, fmt.Errorf("读取 headscale 配置失败: %w", err)
	}
	addr := strings.TrimSpace(topValue(text, "listen_addr"))
	if addr == "" {
		return nil, errors.New("headscale 配置里没有 listen_addr")
	}
	port, err := addrPort(addr)
	if err != nil {
		return nil, err
	}
	s.ports = []int{port}
	s.portsAt = time.Now()
	return s.ports, nil
}

// headscalePID 找 headscale 进程。
//
// 先按进程名找（comm 就是可执行文件名）；名字对不上时按监听端口反查
// 持有者——改名部署或者塞进容器时，名字往往不叫 headscale。
func (s *linuxDerpSource) headscalePID(ports []int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pid > 0 && time.Since(s.pidAt) < derpPIDTTL && processComm(s.pid) == "headscale" {
		return s.pid, nil
	}
	pid, err := findProcessByComm("headscale")
	if err != nil {
		var lerr error
		for _, p := range ports {
			if pid, lerr = findPIDByListenPort(p); lerr == nil {
				break
			}
		}
		if lerr != nil {
			return 0, fmt.Errorf("未找到 headscale 进程（按名字找失败：%v；按监听端口 %v 反查也失败：%v）", err, ports, lerr)
		}
	}
	s.pid, s.pidAt = pid, time.Now()
	return pid, nil
}

// scanProcessSockets 扫描指定进程的 socket，返回本地端口落在 ports 里的连接计数。
func scanProcessSockets(pid int, ports []int) ([]derpSample, error) {
	if len(ports) == 0 {
		return nil, errors.New("没有需要统计的监听端口")
	}
	watch := make(map[int]bool, len(ports))
	for _, p := range ports {
		watch[p] = true
	}
	fdDir := filepath.Join("/proc", strconv.Itoa(pid), "fd")
	entries, err := os.ReadDir(fdDir)
	if err != nil {
		return nil, fmt.Errorf("读取进程 %d 的文件描述符失败: %w", pid, err)
	}
	// pidfd 借 fd 是按目标 fd 号借的，所以开一次 pidfd 就能借很多次。
	pidfd, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		return nil, fmt.Errorf("打开进程 %d 的 pidfd 失败（需要 5.3+ 内核与 CAP_SYS_PTRACE）: %w", pid, err)
	}
	defer unix.Close(pidfd)

	var out []derpSample
	for _, e := range entries {
		n, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		fdPath := filepath.Join(fdDir, e.Name())
		link, err := os.Readlink(fdPath)
		if err != nil {
			continue
		}
		inode, ok := socketInode(link)
		if !ok {
			continue
		}
		borrowed, err := unix.PidfdGetfd(pidfd, n, 0)
		if err != nil {
			continue
		}
		sample, ok := readSocketSample(borrowed, inode, watch)
		unix.Close(borrowed)
		if ok {
			out = append(out, sample)
		}
	}
	return out, nil
}

// readSocketSample 从借来的 socket fd 上读连接计数。
func readSocketSample(fd int, inode uint64, watch map[int]bool) (derpSample, bool) {
	// 不是 TCP 套接字就没有 TCP_INFO，跳过。
	info, err := unix.GetsockoptTCPInfo(fd, unix.IPPROTO_TCP, unix.TCP_INFO)
	if err != nil {
		return derpSample{}, false
	}
	local, err := unix.Getsockname(fd)
	if err != nil {
		return derpSample{}, false
	}
	lp, ok := sockPort(local)
	if !ok || !watch[lp] {
		return derpSample{}, false
	}
	peer, err := unix.Getpeername(fd)
	if err != nil {
		// 监听套接字没有对端，跳过。
		return derpSample{}, false
	}
	ip, pp, ok := sockAddr(peer)
	if !ok {
		return derpSample{}, false
	}
	return derpSample{
		ConnKey:  fmt.Sprintf("s%d|%s:%d", inode, ip, pp),
		PeerIP:   ip,
		PeerPort: pp,
		Rx:       info.Bytes_received,
		Tx:       info.Bytes_sent,
	}, true
}

// socketInode 从 /proc/<pid>/fd 的软链接目标里取出 socket 的 inode。
// 目标形如 socket:[12345]。
func socketInode(link string) (uint64, bool) {
	if !strings.HasPrefix(link, "socket:[") || !strings.HasSuffix(link, "]") {
		return 0, false
	}
	n, err := strconv.ParseUint(link[len("socket:["):len(link)-1], 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

// findProcessByComm 找出 comm 精确等于 name 的进程 PID。
func findProcessByComm(name string) (int, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0, err
	}
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid <= 0 {
			continue
		}
		if processComm(pid) == name {
			return pid, nil
		}
	}
	return 0, fmt.Errorf("没有名为 %s 的进程", name)
}

// processComm 读一个进程的 comm（可执行文件名，超过 15 字符会被截断）。
func processComm(pid int) string {
	b, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "comm"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// findPIDByListenPort 反查持有某个监听端口的进程。
//
// 进程名对不上时的兜底：先从 /proc/net/tcp 找出该端口上处于 LISTEN 的
// socket inode，再扫所有进程的 fd 看谁持有它。
func findPIDByListenPort(port int) (int, error) {
	inodes := listenSocketInodes(port)
	if len(inodes) == 0 {
		return 0, fmt.Errorf("端口 %d 上没有监听套接字", port)
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0, err
	}
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid <= 0 {
			continue
		}
		fdDir := filepath.Join("/proc", e.Name(), "fd")
		fds, err := os.ReadDir(fdDir)
		if err != nil {
			continue
		}
		for _, fd := range fds {
			link, err := os.Readlink(filepath.Join(fdDir, fd.Name()))
			if err != nil {
				continue
			}
			ino, ok := socketInode(link)
			if ok && inodes[ino] {
				return pid, nil
			}
		}
	}
	return 0, fmt.Errorf("找不到持有端口 %d 的进程", port)
}

// listenSocketInodes 找出指定端口上处于 LISTEN 状态的 socket inode。
func listenSocketInodes(port int) map[uint64]bool {
	out := map[uint64]bool{}
	for _, path := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(b), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 10 {
				continue
			}
			if fields[3] != "0A" { // TCP_LISTEN
				continue
			}
			_, p, ok := parseHexAddrPort(fields[1])
			if !ok || p != port {
				continue
			}
			ino, err := strconv.ParseUint(fields[9], 10, 64)
			if err != nil {
				continue
			}
			out[ino] = true
		}
	}
	return out
}

// parseHexAddrPort 解析 /proc/net/tcp 里的地址字段，格式是 "0100007F:1F90"。
//
// IPv4 是 4 字节小端；IPv6 是 4 个 32 位字，每个字各自小端。
func parseHexAddrPort(s string) (string, int, bool) {
	i := strings.LastIndex(s, ":")
	if i < 0 {
		return "", 0, false
	}
	addrHex, portHex := s[:i], s[i+1:]
	port, err := strconv.ParseUint(portHex, 16, 32)
	if err != nil {
		return "", 0, false
	}
	switch len(addrHex) {
	case 8:
		var b [4]byte
		for j := 0; j < 4; j++ {
			v, err := strconv.ParseUint(addrHex[j*2:j*2+2], 16, 8)
			if err != nil {
				return "", 0, false
			}
			b[3-j] = byte(v)
		}
		return ipString(b[:]), int(port), true
	case 32:
		var b [16]byte
		for w := 0; w < 4; w++ {
			for j := 0; j < 4; j++ {
				v, err := strconv.ParseUint(addrHex[w*8+j*2:w*8+j*2+2], 16, 8)
				if err != nil {
					return "", 0, false
				}
				b[w*4+3-j] = byte(v)
			}
		}
		return ipString(b[:]), int(port), true
	}
	return "", 0, false
}

// ipString 把字节序列转成地址文本，IPv4 映射的 IPv6 地址还原成 IPv4。
func ipString(b []byte) string {
	ip := net.IP(b)
	if v4 := ip.To4(); v4 != nil {
		return v4.String()
	}
	return ip.String()
}

// sockPort 取 socket 的本地端口。
func sockPort(sa unix.Sockaddr) (int, bool) {
	switch a := sa.(type) {
	case *unix.SockaddrInet4:
		return a.Port, true
	case *unix.SockaddrInet6:
		return a.Port, true
	}
	return 0, false
}

// sockAddr 取对端地址与端口。
func sockAddr(sa unix.Sockaddr) (string, int, bool) {
	switch a := sa.(type) {
	case *unix.SockaddrInet4:
		return net.IP(a.Addr[:]).String(), a.Port, true
	case *unix.SockaddrInet6:
		return ipString(a.Addr[:]), a.Port, true
	}
	return "", 0, false
}

// addrPort 从 "0.0.0.0:18080" 里取出端口。
func addrPort(addr string) (int, error) {
	_, portStr, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil {
		return 0, fmt.Errorf("listen_addr %q 不是 host:port 格式", addr)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 || port > 65535 {
		return 0, fmt.Errorf("listen_addr %q 的端口无效", addr)
	}
	return port, nil
}
