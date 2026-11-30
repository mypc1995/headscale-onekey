//go:build windows

package main

import "errors"

// windowsDerpSource 在 Windows 上不提供中继流量采集。
//
// Windows 上按连接取字节数要走 iphlpapi 的 GetPerTcpConnectionEStats，
// 而它依赖 ETW 的 Microsoft-Windows-TCPIP/Operational 通道：得先开 ETW
// 会话，采完还得关，开一次关一次、还常常因为权限拿不到数据。
// 代价大又不稳定，不如明确声明不支持——运维页给一句「该平台暂不支持」，
// 比摆一堆 0 让人以为「中继没流量」要诚实。
type windowsDerpSource struct{}

// newDerpSource 返回当前平台的数据源。
func newDerpSource(hs *HSClient) derpSource { return &windowsDerpSource{} }

func (s *windowsDerpSource) Collect() ([]derpSample, error) {
	return nil, errors.New("Windows 平台暂不支持采集中继流量")
}

func (s *windowsDerpSource) Info() derpSourceInfo {
	return derpSourceInfo{Unsupported: true}
}
