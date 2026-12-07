# headscale 定制补丁（fork）

上游 headscale v0.29.7 有两个在自建控制面上会真实踩到的缺陷，本目录存放对应的补丁和构建脚本。
部署脚本默认下载官方二进制，**要带上这些修复必须用本目录构建出来的二进制**（`deploy-headscale.sh --binary`）。

## 补丁清单

| 文件 | 修的问题 | 影响面 |
|---|---|---|
| `headscale-stun-endpoint.patch` | STUN 端点被判定为"不值得广播"，不下发给 peer，NAT 后的节点只能绕 DERP 中继 | `hscontrol/state/state.go` + 两处上游单测断言反转 |
| `headscale-derp-resilience.patch` | 拉不到公共 DERP map 就直接退出；本地 map 只支持 YAML，喂 JSON 会静默解析成 0 个区域 | `hscontrol/derp/derp.go` + 新增单测 |
| `headscale-fork-version.patch` | 源码构建的二进制版本自述为 `dev`，运维分不清是不是官方版 | `hscontrol/types/version.go` |

三个补丁互相独立，按文件名顺序应用即可。

## 构建

```bash
cd patches/headscale-v0.29.7
./build-patched-headscale.sh          # 产物：out/headscale
```

需要 `curl`、`tar`、`go >= 1.24`，以及 `git` 或 `patch`。脚本会下载上游 v0.29.7 源码、打补丁、编译，
产物 `headscale version` 应显示 `v0.29.7+stun-patch`。

## 部署

```bash
# 跟官方部署脚本同一个入口，只是把二进制换成本地构建的
sudo bash deploy-headscale.sh --binary ./patches/headscale-v0.29.7/out/headscale
```

替换运行中的二进制用 `mv` 原子替换，直接 `cp` 会报 `ETXTBSY`：

```bash
cp /usr/bin/headscale /usr/bin/headscale.bak-$(date +%Y%m%d-%H%M%S)
cp ./out/headscale /usr/bin/headscale.new && chmod 0755 /usr/bin/headscale.new && mv -f /usr/bin/headscale.new /usr/bin/headscale
systemctl restart headscale
```

## DERP map 兜底（配合 `headscale-derp-resilience.patch`）

补丁让 headscale 在公共 DERP map 拉不到时仍然能启动，配套的配置：

```yaml
derp:
  urls:
    - https://controlplane.tailscale.com/derpmap/default   # 拉得到就用最新的
  paths:
    - /var/lib/headscale/derpmap.json                       # 拉不到就用本地缓存
  auto_update_enabled: true
```

`derpmap.json` 用 `curl https://controlplane.tailscale.com/derpmap/default` 抓取，
配一个每日刷新即可（仓库外的部署脚本里已包含 `refresh-derpmap.sh` 与 systemd timer 的写法）。

## 回滚

把备份的二进制换回去重启即可，配置文件与补丁无关：

```bash
mv -f /usr/bin/headscale.bak-<时间戳> /usr/bin/headscale
systemctl restart headscale
```

## 已验证

- 三个补丁在全新下载的 v0.29.7 源码树上 `git apply --check -p1` 全部干净应用
- `go build ./...` 通过，`go vet ./hscontrol/state/... ./hscontrol/derp/...` 通过
- `go test ./hscontrol/...` 全绿（含新增的 DERP 韧性单测）
- 补丁版二进制已在生产环境运行，`headscale version` = `v0.29.7+stun-patch`
