//go:build !windows

package main

import (
	"net"
	"os"
	"testing"
	"time"
)

// TestParseHexAddrPort 验证 /proc/net/tcp 的十六进制地址解析。
//
// IPv4 是 4 字节小端：0100007F → 127.0.0.1。
// IPv6 是 4 个 32 位字各自小端：00000000000000000000000001000000 → ::1。
func TestParseHexAddrPort(t *testing.T) {
	cases := []struct {
		in    string
		ip    string
		port  int
		valid bool
	}{
		{"0100007F:1F90", "127.0.0.1", 8080, true},
		{"00000000:0050", "0.0.0.0", 80, true},
		{"0100007F:1F91", "127.0.0.1", 8081, true},
		{"00000000000000000000000001000000:1F90", "::1", 8080, true},
		{"0000000000000000FFFF00000100007F:0050", "127.0.0.1", 80, true},
		{"bad", "", 0, false},
		{"0100007F:ZZZZ", "", 0, false},
		{"0100007F", "", 0, false},
	}
	for _, c := range cases {
		ip, port, ok := parseHexAddrPort(c.in)
		if ok != c.valid {
			t.Errorf("parseHexAddrPort(%q) 可用性 %v，期望 %v", c.in, ok, c.valid)
			continue
		}
		if !ok {
			continue
		}
		if ip != c.ip || port != c.port {
			t.Errorf("parseHexAddrPort(%q) = %q:%d，期望 %q:%d", c.in, ip, port, c.ip, c.port)
		}
	}
}

// TestSocketInode 验证 socket 软链接的 inode 解析。
func TestSocketInode(t *testing.T) {
	n, ok := socketInode("socket:[12345]")
	if !ok || n != 12345 {
		t.Errorf("socketInode 得到 %d/%v，期望 12345/true", n, ok)
	}
	for _, bad := range []string{"pipe:[12345]", "/tmp/x", "socket:[abc]", ""} {
		if _, ok := socketInode(bad); ok {
			t.Errorf("socketInode(%q) 不该解析成功", bad)
		}
	}
}

// TestAddrPort 验证 listen_addr 的端口提取。
func TestAddrPort(t *testing.T) {
	p, err := addrPort("0.0.0.0:18080")
	if err != nil || p != 18080 {
		t.Errorf("得到 %d/%v，期望 18080/nil", p, err)
	}
	if _, err := addrPort("18080"); err == nil {
		t.Error("不带冒号的地址应当报错")
	}
	if _, err := addrPort("0.0.0.0:0"); err == nil {
		t.Error("端口 0 应当报错")
	}
}

// TestScanProcessSockets 验证端到端采集：起一个本机 TCP 连接，
// 扫描本进程的 socket 时应当拿到这条连接，并读到累计收发字节。
func TestScanProcessSockets(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		buf := make([]byte, 4096)
		for {
			n, err := c.Read(buf)
			if err != nil {
				return
			}
			if n > 0 {
				c.Write(buf[:n])
			}
		}
	}()
	cl, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	payload := []byte("0123456789")
	if _, err := cl.Write(payload); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)

	port := ln.Addr().(*net.TCPAddr).Port
	samples, err := scanProcessSockets(os.Getpid(), []int{port})
	if err != nil {
		t.Fatalf("采集失败: %v", err)
	}
	if len(samples) != 1 {
		t.Fatalf("应只采到 1 条连接（客户端那条用临时端口，已被排除），得到 %d 条: %+v", len(samples), samples)
	}
	s := samples[0]
	if s.PeerIP != "127.0.0.1" {
		t.Errorf("对端地址应为 127.0.0.1，得到 %q", s.PeerIP)
	}
	if s.ConnKey == "" {
		t.Error("连接键不能为空")
	}
	if s.Rx < uint64(len(payload)) {
		t.Errorf("累计接收应至少 %d 字节，得到 %d", len(payload), s.Rx)
	}
	if s.Tx < uint64(len(payload)) {
		t.Errorf("累计发送应至少 %d 字节，得到 %d", len(payload), s.Tx)
	}
}

// TestScanProcessSocketsFiltersPorts 验证不在监听端口集合里的连接被排除。
func TestScanProcessSocketsFiltersPorts(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		if c, err := ln.Accept(); err == nil {
			defer c.Close()
			buf := make([]byte, 1024)
			for {
				if _, err := c.Read(buf); err != nil {
					return
				}
			}
		}
	}()
	cl, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	time.Sleep(200 * time.Millisecond)

	// 换一个无关端口，应当一条都采不到。
	samples, err := scanProcessSockets(os.Getpid(), []int{1})
	if err != nil {
		t.Fatalf("采集失败: %v", err)
	}
	if len(samples) != 0 {
		t.Errorf("端口不匹配时应采不到连接，得到 %d 条", len(samples))
	}
}
