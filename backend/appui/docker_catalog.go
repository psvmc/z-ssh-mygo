package appui

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
)

type catalogItem struct{ group, ref, desc string }

var dockerCatalog = []catalogItem{
	{"基础系统", "alpine:3.20", "轻量级 Linux，调试与容器基础镜像"},
	{"基础系统", "ubuntu:24.04", "Ubuntu LTS 基础镜像"},
	{"基础系统", "debian:12", "Debian 稳定版基础镜像"},
	{"基础系统", "rockylinux:9", "RHEL 兼容发行版，CentOS 替代"},
	{"Web 与反向代理", "nginx:1.27", "Nginx Web 服务器 / 反向代理"},
	{"Web 与反向代理", "openresty/openresty:1.27.1.1-noble", "基于 Nginx 的 OpenResty"},
	{"Web 与反向代理", "caddy:2.8", "自动 HTTPS 的现代 Web 服务器"},
	{"Web 与反向代理", "traefik:v3.6", "Traefik 反向代理与负载均衡"},
	{"Web 与反向代理", "httpd:2.4", "Apache HTTP Server"},
	{"Web 与反向代理", "tomcat:10.1-jdk17", "Java Web 应用服务器"},
	{"数据库与缓存", "mysql:8.4", "MySQL 8.4 LTS 数据库"},
	{"数据库与缓存", "mariadb:11.4", "MariaDB 11.4 数据库"},
	{"数据库与缓存", "postgres:18", "PostgreSQL 18 数据库"},
	{"数据库与缓存", "redis:7.4", "Redis 7.4 缓存 / KV 存储"},
	{"数据库与缓存", "mongo:7.0", "MongoDB 7.0 文档数据库"},
	{"消息队列与中间件", "rabbitmq:3.13-management", "RabbitMQ 消息队列（带管理界面）"},
	{"消息队列与中间件", "zookeeper:3.9", "ZooKeeper 协调服务"},
	{"消息队列与中间件", "apache/kafka:3.8.0", "Kafka 消息队列（官方镜像）"},
	{"消息队列与中间件", "nacos/nacos-server:v3.3.1", "Nacos 配置与注册中心"},
	{"消息队列与中间件", "emqx/emqx:5.8.3", "EMQX MQTT 消息服务器"},
	{"研发协作", "gitea/gitea:28.5.0", "Gitea 轻量级 Git 代码托管"},
	{"研发协作", "hub.zentao.net/app/zentao:23.0", "禅道 项目管理与缺陷跟踪"},
	{"运行环境", "node:24.24.0-alpine", "Node.js 24 精简运行环境"},
	{"运行环境", "python:3.12.7-slim", "Python 3.12 精简运行环境"},
	{"运行环境", "eclipse-temurin:17.0.13_11-jdk", "Java 17 运行环境（Temurin）"},
	{"运行环境", "golang:1.22.8-alpine", "Go 1.22 构建环境"},
	{"运维与监控", "portainer/portainer-ce:2.21.4", "Portainer Docker 可视化管理"},
	{"运维与监控", "prom/prometheus:v2.54.1", "Prometheus 监控采集"},
	{"运维与监控", "grafana/grafana:11.2.0", "Grafana 监控面板"},
	{"运维与监控", "jenkins/jenkins:2.462.3-lts", "Jenkins CI/CD"},
}

func dockerPullPanel(a *App, t *TerminalTab, sid string, images *ui.Signal[[]dockerImage], keyword *ui.Signal[string], dataActions func()) {
	active := ui.NewSignal(dockerCatalog[0].group)
	headings := map[string]ui.Element{}
	dlgToolbar(func() {
		dlgSearchInput(keyword, "搜索镜像名称、标签、用途…", 0)
		ui.Dynamic(func() {
			q := strings.ToLower(strings.TrimSpace(keyword.Get()))
			if q == "" {
				ui.Textf("共 %d 个常用镜像", len(dockerCatalog)).Style(subtleSt)
				return
			}
			n := 0
			for _, v := range dockerCatalog {
				if v.matches(q) {
					n++
				}
			}
			ui.Textf("%d / %d", n, len(dockerCatalog)).Style(subtleSt)
		})
		dataActions()
	})
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(14))).Children(func() {
		ui.Dynamic(func() {
			q := strings.ToLower(strings.TrimSpace(keyword.Get()))
			groups := []string{}
			byGroup := map[string][]catalogItem{}
			for _, v := range dockerCatalog {
				if !v.matches(q) {
					continue
				}
				if len(byGroup[v.group]) == 0 {
					groups = append(groups, v.group)
				}
				byGroup[v.group] = append(byGroup[v.group], v)
			}
			if len(groups) == 0 {
				dlgEmpty("没有匹配的常用镜像")
				return
			}
			if q == "" {
				ui.Column().Style(s.Of(s.Width(168), s.Height(s.Fill), s.Gap(4), s.Padding(8), s.Background(colSidebar), s.Radius(10))).Children(func() {
					for _, name := range groups {
						ui.Row().Style(s.Of(s.Width(s.Fill), s.Radius(7), s.Align(s.Center), s.Padding(10, 8), s.Cursor(s.CursorPointer), s.Dynamic(func() s.Attr {
							if active.Get() == name {
								return s.Background(colAccentSoft)
							}
							return s.Background(s.Transparent)
						}))).OnClick(func() { active.Set(name); headings[name].ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Start}) }).Children(func() {
							ui.Text(name).Style(labelSt)
							ui.Spacer()
							ui.Textf("%d", len(byGroup[name])).Style(subtleSt)
						})
					}
				})
			}
			local := map[string]bool{}
			for _, img := range images.Get() {
				local[img.Name+":"+img.Tag] = true
			}
			ui.ScrollView().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(0, 10, 0, 0))).Children(func() {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
					for _, name := range groups {
						headings[name] = ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(8), s.Padding(6, 0))).Children(func() {
							ui.Box().Style(s.Of(s.Width(4), s.Height(15), s.Background(colAccent), s.Radius(2)))
							ui.Text(name).Style(s.Of(s.TextColor(colText), s.FontSize(15), s.FontWeight(s.Semibold)))
							ui.Textf("%d", len(byGroup[name])).Style(subtleSt)
						})
						items := byGroup[name]
						for i := 0; i < len(items); i += 2 {
							ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
								for j := i; j < i+2; j++ {
									if j >= len(items) {
										ui.Box().Style(s.Width(s.Percent(49)))
										continue
									}
									item := items[j]
									cmd := "docker pull " + item.ref
									label := "点击拉取"
									if local[item.ref] {
										label = "重新拉取"
									}
									pull := func() {
										confirmDialog(ui.NewSignal(true), label, fmt.Sprintf("确定拉取镜像 %s？\n%s\n确认后将在终端执行并关闭 Docker 管理窗口。", item.ref, cmd), "拉取", func() { dockerTerminal(t, sid, cmd) })
									}
									ui.Column().Style(s.Of(s.Width(s.Percent(49)), s.Padding(12), s.Gap(8), s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder), s.Radius(10), s.Cursor(s.CursorPointer))).OnClick(pull).Children(func() {
										ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.Align(s.Center))).Children(func() {
											ui.Text(item.ref).Style(s.Of(s.MinWidth(0), s.TextColor(colText), s.FontWeight(s.Semibold), s.SingleLine(true))).Tooltip("点击复制：" + item.ref).OnClick(func() { ui.Current().WriteClipboard(item.ref); toast("已复制镜像名") })
											copyChip(a, item.ref)
											ui.Spacer()
											if local[item.ref] {
												dlgTag("本地已有", colAccentHover, colAccentSoft)
											}
										})
										ui.Text(item.desc).Style(s.Of(s.TextColor(colTextMuted), s.FontSize(12), s.SingleLine(true))).Tooltip(item.desc)
										ui.Text(label).Style(s.Of(s.FontSize(12), s.TextColor(colAccentHover)))
									})
								}
							})
						}
					}
				})
			})
		})
	})
}
func (v catalogItem) matches(q string) bool {
	return strings.Contains(strings.ToLower(v.group+" "+v.ref+" "+v.desc), q)
}
