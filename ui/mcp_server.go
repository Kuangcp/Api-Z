package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"api-z/app"
	"api-z/mcpserver"
)

func (r *Root) mcpServerSettings(c *ui.Context, t *ui.Theme) {
	ui.Column(c).Gap(10).Children(func() {
		settingsSection(c, t, "MCP Server（对外）", func() {
			ui.Text(c, "让 AI 通过 Streamable HTTP 读取/执行本应用的 HTTP 请求；第一版不发写权限。").
				FontSize(11).TextColor(t.TextMuted)
			if ui.Checkbox(c, &r.mcpCfg.Enabled, "启用 MCP Server").Changed() {
				r.mcpServerMsg = "修改后点「保存并应用」"
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "监听地址").Width(100).TextColor(t.TextMuted)
				ui.TextInput(c, &r.mcpCfg.Listen).Placeholder("127.0.0.1:4765").Grow(1)
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Bearer token").Width(100).TextColor(t.TextMuted)
				ui.TextInput(c, &r.mcpCfg.Token).Password().Grow(1)
				if ui.Button(c, "生成").Clicked() {
					r.mcpCfg.Token = mcpserver.NewToken()
					r.mcpServerMsg = "已生成新 token，点保存并应用后生效"
				}
				if ui.Button(c, "复制").Disabled(r.mcpCfg.Token == "").Clicked() {
					c.WriteClipboard(r.mcpCfg.Token)
					c.Toast("已复制 MCP token")
				}
			})
			ui.Text(c, "Endpoint: "+r.mcpEndpoint()).FontSize(10.5).TextColor(t.TextMuted).SingleLine()
		})

		settingsSection(c, t, "权限", func() {
			if ui.Checkbox(c, &r.mcpCfg.Permissions.Read, "Read：上下文/集合/请求/历史/环境元数据").Changed() {
			}
			if ui.Checkbox(c, &r.mcpCfg.Permissions.Execute, "Execute：发送请求 / 运行集合").Changed() {
			}
			if ui.Checkbox(c, &r.mcpCfg.Permissions.Secrets, "Secrets：返回 Header/Auth/环境值/响应正文").Changed() {
			}
			ui.Text(c, "Secrets 仅在你明确需要让 AI 看敏感内容时开启；默认不返回。").
				FontSize(10.5).TextColor(t.TextMuted)
		})

		settingsSection(c, t, "运行", func() {
			ui.Row(c).Gap(8).Children(func() {
				if ui.PrimaryButton(c, "保存并应用").Clicked() {
					r.saveMCPServerSettings()
				}
				if ui.Button(c, "停止").Disabled(r.mcpServer == nil || !r.mcpServer.Running()).Clicked() {
					if err := r.stopMCPServer(); err != nil {
						r.mcpServerErr = err.Error()
					} else {
						r.mcpServerMsg = "MCP Server 已停止"
					}
				}
				if r.mcpServer != nil && r.mcpServer.Running() {
					ui.Text(c, "运行中 "+r.mcpServer.Endpoint()).FontSize(10.5).TextColor(t.Success)
				}
			})
			if r.mcpServerErr != "" {
				ui.Text(c, r.mcpServerErr).FontSize(11.5).TextColor(t.Danger)
			} else if r.mcpServerMsg != "" {
				ui.Text(c, r.mcpServerMsg).FontSize(11.5).TextColor(t.TextMuted)
			}
			ui.Text(c, "MCP 客户端配置：Endpoint 使用上面的地址，Header 加 Authorization: Bearer <token>。").
				FontSize(10.5).TextColor(t.TextMuted)
		})
	})
}

func (r *Root) mcpEndpoint() string {
	if r.mcpServer != nil && r.mcpServer.Running() {
		return r.mcpServer.Endpoint()
	}
	return "http://127.0.0.1:4765/mcp"
}

func (r *Root) saveMCPServerSettings() {
	r.mcpCfg = mcpserver.NormalizeConfig(r.mcpCfg)
	if err := mcpserver.SaveConfig(r.mcpServerPath, r.mcpCfg); err != nil {
		r.mcpServerErr = "保存 MCP Server 配置失败: " + err.Error()
		return
	}
	if !r.mcpCfg.Enabled {
		if err := r.stopMCPServer(); err != nil {
			r.mcpServerErr = err.Error()
			return
		}
		r.mcpServerErr = ""
		r.mcpServerMsg = "MCP Server 已关闭"
		return
	}
	if err := r.startMCPServer(); err != nil {
		r.mcpServerErr = "启动 MCP Server 失败: " + err.Error()
		return
	}
	r.mcpServerErr = ""
	r.mcpServerMsg = "MCP Server 已启动"
	r.status = "MCP Server: " + r.mcpServer.Endpoint()
}

func (r *Root) startMCPServer() error {
	if r.mcpCfg.Token == "" {
		r.mcpCfg.Token = mcpserver.NewToken()
		_ = mcpserver.SaveConfig(r.mcpServerPath, r.mcpCfg)
	}
	if err := r.stopMCPServer(); err != nil {
		return err
	}
	cfg := mcpserver.NormalizeConfig(r.mcpCfg)
	srv := mcpserver.New(mcpserver.Options{Store: r.store, Paths: r.paths, Config: cfg,
		OpenRequest: r.mcpOpenRequest, SendRequest: r.mcpSendRequest})
	if err := srv.Start(context.Background()); err != nil {
		return err
	}
	r.mcpServer = srv
	r.mcpCfg = cfg
	return nil
}

func (r *Root) stopMCPServer() error {
	if r.mcpServer == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := r.mcpServer.Stop(ctx)
	r.mcpServer = nil
	return err
}

func (r *Root) mcpOnUI(ctx context.Context, fn func()) error {
	if r.win == nil {
		fn()
		return nil
	}
	done := make(chan struct{})
	r.win.Update(func() {
		fn()
		close(done)
	})
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *Root) mcpSendRequest(ctx context.Context, id string, opts app.MCPSendOptions) (app.RunOneResult, error) {
	var sess *app.Session
	var req app.Request
	var setupErr error
	if err := r.mcpOnUI(ctx, func() {
		r.openRequest(id)
		var ed *Editor
		for _, candidate := range r.tabs {
			if candidate.ID == id {
				ed = candidate
				break
			}
		}
		if ed == nil {
			setupErr = fmt.Errorf("请求未打开")
			return
		}
		if ed.isWS() {
			setupErr = fmt.Errorf("WebSocket 请求暂不支持 MCP send")
			return
		}
		if _, ok := app.MCPRequestInfo(ed.MetaJSON); ok || strings.EqualFold(ed.Method, "MCP") {
			setupErr = fmt.Errorf("MCP 请求暂不支持 MCP send")
			return
		}
		if existing := r.sessions[id]; existing != nil && existing.Running() {
			setupErr = fmt.Errorf("请求正在运行，稍后重试")
			return
		}
		if opts.Environment != "" {
			found := false
			for _, e := range r.env.Environments {
				if e.Name == opts.Environment {
					found = true
					break
				}
			}
			if !found {
				setupErr = fmt.Errorf("环境不存在")
				return
			}
		}
		ed.syncBody()
		vars := r.env.MapNamed(opts.Environment)
		spec, err := app.BuildSpecE(ed.Method, ed.URL, ed.Headers, ed.Params, ed.Body,
			r.tree.EffectiveAuth(ed.ID), vars)
		if err != nil {
			setupErr = err
			return
		}
		if opts.Timeout <= 0 {
			opts.Timeout = 120 * time.Second
		}
		spec.RequestTimeout = opts.Timeout
		spec.ReadTimeout = opts.Timeout
		sess = r.session(id)
		req = app.Request{}
		if meta, ok := r.tree.Request(id); ok {
			req = meta
		}
		ed.AssertionResults = nil
		ed.ExtractionResults = nil
		ed.SchemaResult = app.SchemaValidation{}
		ed.assertionSource = ""
		ed.RawList.FollowEnd = true
		ed.ModelList.FollowEnd = true
		ed.AguiList.FollowEnd = true
		if r.agentRuns != nil {
			r.agentRuns.ApplyToolResults(spec.Body, id)
		}
		sess.SetRunHint(app.MergeRunHints(app.RunHintFromMeta(ed.MetaJSON), app.RunHintFromSpec(spec)))
		sess.Start(spec)
		r.status = "MCP 发送: " + ed.Method + " " + app.RedactURL(spec.URL)
	}); err != nil {
		return app.RunOneResult{}, err
	}
	if setupErr != nil {
		return app.RunOneResult{}, setupErr
	}
	if sess == nil {
		return app.RunOneResult{}, fmt.Errorf("Session 未启动")
	}
	done := make(chan struct{})
	go func() { sess.Wait(); close(done) }()
	select {
	case <-ctx.Done():
		sess.Cancel()
		<-done
		result := app.SessionResult(sess, req, opts.MaxBody)
		return result, fmt.Errorf("请求被取消或超时: %w", ctx.Err())
	case <-done:
	}
	result := app.SessionResult(sess, req, opts.MaxBody)
	if result.Error != "" {
		return result, fmt.Errorf("%s", result.Error)
	}
	return result, nil
}

func (r *Root) mcpOpenRequest(ctx context.Context, id string) error {
	if r.win == nil {
		r.openRequest(id)
		return nil
	}
	done := make(chan struct{})
	r.win.Update(func() {
		r.openRequest(id)
		close(done)
	})
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *Root) mcpServerStatus() string {
	if r.mcpServer == nil || !r.mcpServer.Running() {
		return "未启动"
	}
	return fmt.Sprintf("运行中 %s", r.mcpServer.Endpoint())
}
