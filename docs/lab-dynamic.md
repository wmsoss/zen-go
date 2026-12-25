# Lab 动态注册表设计

## 问题

Lab 页卡片此前硬编码在 `app/internal/web/pages.go`，介绍页路由硬编码在
`web.go`。每加一个实验（例如单滴汞存档页）都要改 Go 代码、重建、重启
部署；Hugo 静态页又被 nginx 的 `/lab` 前缀反代遮蔽，放不进 Lab 列表。

## 方案

Lab 条目改为数据驱动：一个条目一个目录，目录即注册表。

```text
/opt/zhonger/lab/            # ZHONGER_LAB_DIR，生产目录
  mercury/
    lab.json                 # 清单：标题/简介/标签/跳转
  my-experiment/
    lab.json
    index.html               # 实验页本体
    assets/…                 # js/css/图片/glb 等静态资产
```

Go 服务每次请求时扫描该目录生成卡片列表。丢目录、改 `lab.json`、调管理
接口都立即生效，不改代码、不重建、不重启。内置四张卡（图文样本、用量、
过审系统、zensync）保留为代码内种子条目，动态条目同 slug 时覆盖内置，
以后把介绍页迁出代码只需丢一个目录。

## 条目类型

| type | 含义 | 卡片点击 |
| --- | --- | --- |
| `experiment` | 目录内有入口文件 | 打开 `/lab/<slug>/`，资产走 `/lab/<slug>/*` |
| `link` | 只有清单，指向已有页面 | 跳 `href`（站内路径或外链） |
| `page` | 介绍页，语义同 link | 跳 `href` |

## lab.json 清单

```json
{
  "slug": "mercury",
  "title": "单滴汞实验",
  "summary": "流体同步滚动试验，未通过验收，存档看效果。",
  "tag": "实验 · 未通过",
  "type": "link",
  "href": "/experiments/mercury/",
  "status": "published",
  "sort": 50
}
```

字段：`slug`（小写字母数字连字符，`review`/`zensync`/`api`/`admin` 保留）、
`title`、`summary`、`tag`（卡片角标）、`type`、`href`（link/page 必填）、
`entry`（experiment 入口，默认 `index.html`）、`status`
（`published`/`draft`，草稿不在公开页出现且直达 404）、`sort`
（小的在前，同值按创建时间倒序）、`created`（缺省自动填当天）。

## 管理接口

管理接口挂在既有后台监听（只绑 Tailscale 内网，公网 nginx 不代理），
沿用 `Authorization: Bearer $ZHONGER_ADMIN_TOKEN`，未设口令一律 503。

给已有页面挂入口（最短路径，一条命令上架）：

```bash
curl -X POST http://100.91.194.96:8081/admin/api/lab/link \
  -H "Authorization: Bearer $ZHONGER_ADMIN_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"slug":"mercury","title":"单滴汞实验","summary":"流体同步滚动试验，未通过验收，存档看效果。","tag":"实验 · 未通过","href":"/experiments/mercury/","sort":50}'
```

上传实验包（zip 根目录含 `lab.json` + 入口文件，原子替换同 slug 旧版，
校验失败不影响线上旧版）：

```bash
# 打包：目录内放 lab.json、index.html 及资产
cd my-experiment && zip -r ../my-experiment.zip . && cd ..
curl -X POST http://100.91.194.96:8081/admin/api/lab/install \
  -H "Authorization: Bearer $ZHONGER_ADMIN_TOKEN" \
  -F file=@my-experiment.zip
# 上线后打开 https://zhong-er.com/lab/<slug>/
```

其余接口：

```bash
# 列表（含草稿）
curl http://100.91.194.96:8081/admin/api/lab -H "Authorization: Bearer $ZHONGER_ADMIN_TOKEN"
# 下架 / 上架（只改 status，不删文件）
curl -X POST http://100.91.194.96:8081/admin/api/lab/mercury/status \
  -H "Authorization: Bearer $ZHONGER_ADMIN_TOKEN" -d '{"status":"draft"}'
# 删除（真删除，无回收站）
curl -X DELETE http://100.91.194.96:8081/admin/api/lab/mercury \
  -H "Authorization: Bearer $ZHONGER_ADMIN_TOKEN"
```

不用接口也行：直接把目录拷到服务器 `ZHONGER_LAB_DIR` 下即上架，
删目录即下架，改 `lab.json` 即改卡片文案。

## 安全边界

- 写入口只有内网后台 + Bearer 口令，与商品/订单后台同一模型；
  公开端只读。
- zip 限额：本体 50MB、解压 200MB、2000 个文件；资产扩展名白名单
  （html/js/css/图片/glb/wasm/字体/音视频等），可执行文件与符号链接拒绝。
- 路径穿越三层拦截：清单路径校验、zip 条目校验、资产解析时
  符号链接与目录逃逸检查。
- 实验页响应带 CSP（允许自有内联脚本/WebGL，锁死来源与嵌入方）、
  `X-Content-Type-Options: nosniff`、`Cache-Control: no-cache`，
  改完刷新即见新版。
- 坏清单条目跳过不拖垮 Lab 整页。

## 部署变更（一次性）

1. 服务环境加 `ZHONGER_LAB_DIR=/opt/zhonger/lab`，目录归服务用户可写。
2. 部署新版二进制并重启一次。此后新增实验零部署。
3. nginx 无需改动：`/lab` 前缀已反代到 Go，动态条目全在该前缀下。

## 已验证

- 单元测试：清单上架/草稿过滤、zip 安装与同 slug 原子替换、
  坏包拒绝（无清单/非法扩展名/保留 slug/缺入口）、动态覆盖内置。
- 本地冒烟：link 接口挂单滴汞、zip 接口上实验包，`/lab` 两张卡出现，
  `/lab/demo/` 与资产 200，路径穿越 404，未授权管理接口 401，
  转草稿后公开直达 404。
