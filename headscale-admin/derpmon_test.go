package main

import (
	"errors"
	"sync"
	"testing"
	"time"
)

// fakeDerpSource 是可控的数据源，用来把记账逻辑单独拎出来测。
type fakeDerpSource struct {
	mu      sync.Mutex
	samples []derpSample
	err     error
	info    derpSourceInfo
}

func (f *fakeDerpSource) Collect() ([]derpSample, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.samples, f.err
}

func (f *fakeDerpSource) Info() derpSourceInfo { return f.info }

func (f *fakeDerpSource) set(samples []derpSample, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.samples, f.err = samples, err
}

func newTestDerpMonitor() *DerpMonitor {
	return &DerpMonitor{
		src:    &fakeDerpSource{},
		conns:  map[string]*derpConnState{},
		groups: map[string]*derpGroupState{},
	}
}

// TestDerpApplyCountsFirstObservationWhole 验证一条连接第一次出现时，
// 它在内核里的累计值整体计入累计，但速率算 0。
func TestDerpApplyCountsFirstObservationWhole(t *testing.T) {
	m := newTestDerpMonitor()
	m.apply([]derpSample{{ConnKey: "k1", PeerIP: "10.0.0.1", PeerPort: 100, Rx: 1000, Tx: 2000}}, 2)

	g := m.groups["ip:10.0.0.1"]
	if g == nil {
		t.Fatal("没有生成出口 IP 分组")
	}
	if g.accRx != 1000 || g.accTx != 2000 {
		t.Errorf("首次观测应整体计入累计，得到 %d/%d，期望 1000/2000", g.accRx, g.accTx)
	}
	if g.rateRx != 0 || g.rateTx != 0 {
		t.Errorf("首次观测没有区间可算，速率应为 0，得到 %v/%v", g.rateRx, g.rateTx)
	}
	if g.conns != 1 {
		t.Errorf("存活连接数应为 1，得到 %d", g.conns)
	}
}

// TestDerpApplyUsesDeltaForRate 验证第二次观测取差值：累计加上差值，
// 速率等于差值除以间隔。
func TestDerpApplyUsesDeltaForRate(t *testing.T) {
	m := newTestDerpMonitor()
	m.apply([]derpSample{{ConnKey: "k1", PeerIP: "10.0.0.1", Rx: 1000, Tx: 2000}}, 2)
	m.apply([]derpSample{{ConnKey: "k1", PeerIP: "10.0.0.1", Rx: 3000, Tx: 5000}}, 2)

	g := m.groups["ip:10.0.0.1"]
	if g == nil {
		t.Fatal("分组不见了")
	}
	if g.accRx != 3000 || g.accTx != 5000 {
		t.Errorf("累计应为 1000+2000 / 2000+3000，得到 %d/%d", g.accRx, g.accTx)
	}
	wantRx := float64(2000) / 2 / 1024
	wantTx := float64(3000) / 2 / 1024
	if g.rateRx != wantRx || g.rateTx != wantTx {
		t.Errorf("速率应为 %v/%v，得到 %v/%v", wantRx, wantTx, g.rateRx, g.rateTx)
	}
}

// TestDerpApplyDropsVanishedConnection 验证连接消失后基线被删掉，
// 但已经统计到的累计值不会被清零。
func TestDerpApplyDropsVanishedConnection(t *testing.T) {
	m := newTestDerpMonitor()
	m.apply([]derpSample{{ConnKey: "k1", PeerIP: "10.0.0.1", Rx: 1000}}, 2)
	m.apply(nil, 2)

	if len(m.conns) != 0 {
		t.Errorf("消失的连接应从基线里删掉，还剩 %d 条", len(m.conns))
	}
	g := m.groups["ip:10.0.0.1"]
	if g == nil {
		t.Fatal("分组不见了")
	}
	if g.accRx != 1000 {
		t.Errorf("累计值不应随连接消失而清零，得到 %d", g.accRx)
	}
	if g.conns != 0 {
		t.Errorf("存活连接数应为 0，得到 %d", g.conns)
	}
	if g.rateRx != 0 {
		t.Errorf("连接没了就不该再报速率，得到 %v", g.rateRx)
	}
}

// TestDerpApplyNoNegativeOnCounterReset 验证内核计数倒退时按 0 记，
// 不会把累计记成负数。
func TestDerpApplyNoNegativeOnCounterReset(t *testing.T) {
	m := newTestDerpMonitor()
	m.apply([]derpSample{{ConnKey: "k1", PeerIP: "198.51.100.9", Rx: 5000, Tx: 5000}}, 2)
	m.apply([]derpSample{{ConnKey: "k1", PeerIP: "198.51.100.9", Rx: 10, Tx: 10}}, 2)

	g := m.groups["ip:198.51.100.9"]
	if g == nil {
		t.Fatal("分组不见了")
	}
	if g.accRx != 5000 || g.accTx != 5000 {
		t.Errorf("计数倒退不应改变累计，得到 %d/%d", g.accRx, g.accTx)
	}
	if g.rateRx < 0 || g.rateTx < 0 {
		t.Errorf("速率不应为负，得到 %v/%v", g.rateRx, g.rateTx)
	}
}

// TestDerpGroupKeyPrefersNode 验证第二层填了节点标识时按节点分组。
func TestDerpGroupKeyPrefersNode(t *testing.T) {
	s := derpSample{PeerIP: "198.51.100.9", NodeKey: "nodekey", NodeName: "nas"}
	if got := derpGroupKey(s); got != "node:nodekey" {
		t.Errorf("有节点标识时应按节点分组，得到 %q", got)
	}
	if got := derpGroupLabel(s); got != "nas" {
		t.Errorf("展示名应取节点名，得到 %q", got)
	}
	if got := derpGroupKey(derpSample{PeerIP: "198.51.100.9"}); got != "ip:198.51.100.9" {
		t.Errorf("没有节点标识时应按出口 IP 分组，得到 %q", got)
	}
}

// TestDerpSnapshotSortsByTraffic 验证快照按流量从大到小排。
func TestDerpSnapshotSortsByTraffic(t *testing.T) {
	m := newTestDerpMonitor()
	m.apply([]derpSample{{ConnKey: "a", PeerIP: "198.51.100.9", Rx: 100}}, 2)
	m.apply([]derpSample{{ConnKey: "b", PeerIP: "2.2.2.2", Rx: 900}}, 2)

	snap := m.snapshotLocked(time.Now(), derpSourceInfo{})
	if len(snap.Groups) != 2 {
		t.Fatalf("应有 2 个分组，得到 %d", len(snap.Groups))
	}
	if snap.Groups[0].Label != "2.2.2.2" {
		t.Errorf("流量大的应排在前面，得到 %q", snap.Groups[0].Label)
	}
	if snap.RxBytes != 1000 {
		t.Errorf("总接收应为 1000，得到 %d", snap.RxBytes)
	}
}

// TestDerpMonitorReportsSourceError 验证数据源报错时快照标记为不可用，
// 但不会 panic，累计值也不会被清掉。
func TestDerpMonitorReportsSourceError(t *testing.T) {
	src := &fakeDerpSource{}
	m := NewDerpMonitor(src)
	src.set([]derpSample{{ConnKey: "k1", PeerIP: "198.51.100.9", Rx: 100}}, nil)
	m.sample()
	src.set(nil, errors.New("boom"))
	m.sample()

	snap := m.Snapshot()
	if snap.Available {
		t.Error("数据源报错时应标记为不可用")
	}
	if snap.Error == "" {
		t.Error("应带上错误原因")
	}
	if snap.RxBytes != 100 {
		t.Errorf("报错不应清掉已统计到的累计值，得到 %d", snap.RxBytes)
	}
	if snap.RxRate != 0 {
		t.Errorf("报错后不该再报速率，得到 %v", snap.RxRate)
	}
}

// TestDerpMonitorNilSource 验证数据源为 nil 时监控不会崩。
func TestDerpMonitorNilSource(t *testing.T) {
	m := NewDerpMonitor(nil)
	snap := m.Snapshot()
	if snap.Available {
		t.Error("没有数据源时不应报告可用")
	}
}
