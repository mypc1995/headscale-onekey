package main

import (
	"sort"
	"sync"
	"time"
)

// 中继（DERP）流量监控的第一层：管理界面自己采本机内核的 TCP 表，
// 统计 headscale 监听端口上每条连接累计收发的字节数。
//
// 口径必须写在界面上，不能让人误读：
//   - DERP 只转发 WireGuard 加密包，所以这里只有字节数，看不到任何内容；
//   - headscale 的 API 与内置 DERP 共用同一个监听端口，所以统计的是
//     「该端口上的全部流量」。中继流量是 MB~GB 级、API 是 KB 级，
//     排序看下来就能区分，量级差着好几个数量级。
//
// 分组维度是对端的公网出口 IP：节点在 NAT 后面，headscale 并不知道
// 节点的公网地址，映射不到节点名。要按节点统计得靠上游暴露 per-node
// 统计，那是第二层（见 derpSource 的说明）。
//
// 采集层按平台拆开：Linux 读 /proc 与 TCP_INFO（derpmon_linux.go），
// Windows 暂不支持（derpmon_windows.go）；本文件只管结构与记账。

// derpSample 是一次采样里的单条连接计数。
type derpSample struct {
	// ConnKey 是连接的唯一标识。
	//
	// 它必须能区分「同一条连接的两次观测」与「重连后的新连接」：
	// 前者用累计值的差值记账，后者要整体重新计。内核的 socket inode
	// 天然满足这个要求——同一条连接 inode 不变，重连必然换 inode。
	ConnKey  string
	PeerIP   string
	PeerPort int
	Rx       uint64 // 本机累计收到的字节（对端 → 本机）
	Tx       uint64 // 本机累计发出的字节（本机 → 对端）
	// NodeKey / NodeName 只有第二层（上游 per-node 统计）才会填。
	NodeKey  string
	NodeName string
}

// derpSource 是中继流量的数据源。
//
// 第一层（本仓库当前实现）：读本机内核的 TCP 表，按连接取累计字节数。
//
// 第二层（预留口子）：上游 headscale 暴露 per-node 统计之后，实现同一个
// 接口换掉采集层即可——derpSample 里的 NodeKey/NodeName 一填上，
// 分组维度会自动从「出口 IP」变成「节点」，上层不用改。
type derpSource interface {
	// Collect 采一次，返回本次观测到的全部连接。
	Collect() ([]derpSample, error)
	// Info 描述数据源状态，供界面标注统计口径与来源。
	Info() derpSourceInfo
}

// derpSourceInfo 是数据源的状态说明。
type derpSourceInfo struct {
	Unsupported bool  // 当前平台不支持采集
	PID         int   // headscale 进程 PID
	Ports       []int // 纳入统计的本地监听端口
}

// DerpGroup 是一组连接的统计。
//
// 第一层按对端公网出口 IP 分组；第二层有节点标识时按节点分组。
type DerpGroup struct {
	Label    string  `json:"label"` // 展示名：节点名或出口 IP
	PeerIP   string  `json:"peer_ip"`
	NodeKey  string  `json:"node_key,omitempty"`
	NodeName string  `json:"node_name,omitempty"`
	Conns    int     `json:"conns"` // 当前存活连接数
	RxBytes  uint64  `json:"rx_bytes"`
	TxBytes  uint64  `json:"tx_bytes"`
	RxRate   float64 `json:"rx_rate"` // KB/s
	TxRate   float64 `json:"tx_rate"`
}

// DerpPoint 是中继流量曲线上的一个采样点（KB/s）。
type DerpPoint struct {
	Rx float64 `json:"rx"`
	Tx float64 `json:"tx"`
}

// DerpSnapshot 是中继流量监控的一次快照。
type DerpSnapshot struct {
	Available   bool        `json:"available"`
	Unsupported bool        `json:"unsupported"`
	Error       string      `json:"error,omitempty"`
	PID         int         `json:"pid"`
	Ports       []int       `json:"ports"`
	Conns       int         `json:"conns"`
	RxBytes     uint64      `json:"rx_bytes"`
	TxBytes     uint64      `json:"tx_bytes"`
	RxRate      float64     `json:"rx_rate"`
	TxRate      float64     `json:"tx_rate"`
	Groups      []DerpGroup `json:"groups"`
	History     []DerpPoint `json:"history"`
	Updated     string      `json:"updated"`
}

const (
	// derpInterval 是采样间隔。
	derpInterval = 2 * time.Second
	// derpHistoryLen 是曲线保留的点数：60 点 × 2 秒 = 2 分钟。
	derpHistoryLen = 60
	// derpMaxGroups 是界面上最多展示的分组数。
	//
	// 分组是按对端出口 IP 聚合的，理论上会随着新节点接入一直增长。
	// 累计值全留在内存里，但表格只展示流量最大的前 N 个，剩下的
	// 排不进表格不影响总量统计。
	derpMaxGroups = 50
)

// derpConnState 是一条连接的记账状态。
type derpConnState struct {
	key      string
	peerIP   string
	peerPort int
	nodeKey  string
	nodeName string
	rx       uint64 // 上一次观测到的内核累计值
	tx       uint64
	rateRx   float64 // KB/s
	rateTx   float64
}

// derpGroupState 是一个分组的累计状态。
type derpGroupState struct {
	key      string
	label    string
	peerIP   string
	nodeKey  string
	nodeName string
	accRx    uint64
	accTx    uint64
	rateRx   float64
	rateTx   float64
	conns    int
}

// DerpMonitor 每 2 秒采一次中继流量，算出实时速率并保留最近 60 个点。
type DerpMonitor struct {
	mu       sync.RWMutex
	src      derpSource
	conns    map[string]*derpConnState
	groups   map[string]*derpGroupState
	history  []DerpPoint
	snap     DerpSnapshot
	lastTime time.Time
}

// NewDerpMonitor 起一个中继流量监控。src 为 nil 时不采集。
func NewDerpMonitor(src derpSource) *DerpMonitor {
	m := &DerpMonitor{src: src, conns: map[string]*derpConnState{}, groups: map[string]*derpGroupState{}}
	if src == nil {
		return m
	}
	m.sample()
	go func() {
		t := time.NewTicker(derpInterval)
		defer t.Stop()
		for range t.C {
			m.sample()
		}
	}()
	return m
}

func (m *DerpMonitor) sample() {
	now := time.Now()
	var samples []derpSample
	var err error
	if m.src != nil {
		samples, err = m.src.Collect()
	}
	info := m.srcInfo()

	m.mu.Lock()
	defer m.mu.Unlock()

	dt := derpInterval.Seconds()
	first := m.lastTime.IsZero()
	if !first {
		if d := now.Sub(m.lastTime).Seconds(); d > 0 {
			dt = d
		}
	}

	if err != nil {
		// 采集失败：累计值留着（不清零，那是已经统计到的真实流量），
		// 但速率置零——没有新数据就不能报速率，否则界面会显示一个
		// 停在旧值上的假速率。
		for _, g := range m.groups {
			g.rateRx, g.rateTx, g.conns = 0, 0, 0
		}
		m.conns = map[string]*derpConnState{}
		m.snap = m.snapshotLocked(now, info)
		m.snap.Available = false
		m.snap.Error = err.Error()
		m.snap.History = append([]DerpPoint{}, m.history...)
		m.lastTime = now
		return
	}

	m.apply(samples, dt)
	// 曲线上的新点要用到这一次的速率，所以先从分组里加出来再入历史。
	point := DerpPoint{}
	for _, g := range m.groups {
		point.Rx += g.rateRx
		point.Tx += g.rateTx
	}
	if !first {
		m.history = append(m.history, point)
		if len(m.history) > derpHistoryLen {
			m.history = m.history[len(m.history)-derpHistoryLen:]
		}
	}
	m.snap = m.snapshotLocked(now, info)
	m.snap.History = append([]DerpPoint{}, m.history...)
	m.lastTime = now
}

// srcInfo 取数据源状态，src 为 nil 时给一份「不支持」的状态。
func (m *DerpMonitor) srcInfo() derpSourceInfo {
	if m.src == nil {
		return derpSourceInfo{Unsupported: true}
	}
	return m.src.Info()
}

// apply 把一次采样折算成速率并累加进累计值。
//
// 记账规则：
//   - 一条连接第一次出现时，它在内核里的累计值整体计入累计——那是这条
//     连接自建立起传输的总量；但速率算 0，第一次观测没有区间可算。
//   - 之后每次观测取累计值的差值，差值同时进累计与速率。
//   - 连接消失就从基线里删掉：重连后内核计数从头开始，拿旧基线去减会
//     得到负数，负数被当成 0 就等于把这段时间的流量全丢了。
//
// 代价：连接在两次采样之间断开时，最后不到一个采样间隔的那点尾巴流量
// 拿不到。这是纯内存采样的固有取舍，换成按节点精确统计才能消掉。
func (m *DerpMonitor) apply(samples []derpSample, dt float64) {
	for _, g := range m.groups {
		g.rateRx, g.rateTx, g.conns = 0, 0, 0
	}

	live := make(map[string]*derpConnState, len(samples))
	for _, s := range samples {
		if s.ConnKey == "" {
			continue
		}
		c, ok := m.conns[s.ConnKey]
		var addRx, addTx uint64
		if !ok {
			c = &derpConnState{key: s.ConnKey, peerIP: s.PeerIP, peerPort: s.PeerPort}
			addRx, addTx = s.Rx, s.Tx
		} else {
			// 计数器倒退（新 socket 复用了同一个 key）时按 0 记，
			// 宁可少记也不要记出负数。
			if s.Rx > c.rx {
				addRx = s.Rx - c.rx
			}
			if s.Tx > c.tx {
				addTx = s.Tx - c.tx
			}
			c.rateRx = float64(addRx) / dt / 1024
			c.rateTx = float64(addTx) / dt / 1024
		}
		c.rx, c.tx = s.Rx, s.Tx
		c.peerIP, c.peerPort = s.PeerIP, s.PeerPort
		c.nodeKey, c.nodeName = s.NodeKey, s.NodeName

		gk := derpGroupKey(s)
		g := m.groups[gk]
		if g == nil {
			g = &derpGroupState{key: gk, label: derpGroupLabel(s), peerIP: s.PeerIP}
			m.groups[gk] = g
		}
		g.accRx += addRx
		g.accTx += addTx
		g.rateRx += c.rateRx
		g.rateTx += c.rateTx
		g.conns++
		if s.NodeKey != "" {
			g.nodeKey, g.nodeName = s.NodeKey, s.NodeName
			g.label = derpGroupLabel(s)
		}
		live[s.ConnKey] = c
	}
	m.conns = live
}

// derpGroupKey 决定一条连接归到哪个分组：有节点标识按节点，否则按出口 IP。
func derpGroupKey(s derpSample) string {
	if s.NodeKey != "" {
		return "node:" + s.NodeKey
	}
	return "ip:" + s.PeerIP
}

// derpGroupLabel 生成分组的展示名。
func derpGroupLabel(s derpSample) string {
	if s.NodeName != "" {
		return s.NodeName
	}
	if s.NodeKey != "" {
		return s.NodeKey
	}
	return s.PeerIP
}

func (m *DerpMonitor) snapshotLocked(now time.Time, info derpSourceInfo) DerpSnapshot {
	snap := DerpSnapshot{
		Available:   true,
		Unsupported: info.Unsupported,
		PID:         info.PID,
		Ports:       append([]int{}, info.Ports...),
		Groups:      []DerpGroup{},
		Updated:     now.Format("15:04:05"),
	}
	groups := make([]DerpGroup, 0, len(m.groups))
	for _, g := range m.groups {
		groups = append(groups, DerpGroup{
			Label:    g.label,
			PeerIP:   g.peerIP,
			NodeKey:  g.nodeKey,
			NodeName: g.nodeName,
			Conns:    g.conns,
			RxBytes:  g.accRx,
			TxBytes:  g.accTx,
			RxRate:   g.rateRx,
			TxRate:   g.rateTx,
		})
		snap.RxBytes += g.accRx
		snap.TxBytes += g.accTx
		snap.RxRate += g.rateRx
		snap.TxRate += g.rateTx
		snap.Conns += g.conns
	}
	// 按流量从大到小排：界面第一眼就要看到谁在跑流量。
	sort.Slice(groups, func(i, j int) bool {
		ti := groups[i].RxBytes + groups[i].TxBytes
		tj := groups[j].RxBytes + groups[j].TxBytes
		if ti != tj {
			return ti > tj
		}
		return groups[i].Label < groups[j].Label
	})
	if len(groups) > derpMaxGroups {
		groups = groups[:derpMaxGroups]
	}
	snap.Groups = groups
	return snap
}

// Snapshot 返回当前快照。
func (m *DerpMonitor) Snapshot() DerpSnapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s := m.snap
	s.Groups = append([]DerpGroup{}, s.Groups...)
	s.History = append([]DerpPoint{}, s.History...)
	s.Ports = append([]int{}, s.Ports...)
	return s
}
