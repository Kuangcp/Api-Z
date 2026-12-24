# 发布与自动更新

发布由 `Kuangcp/Api-Z` 的 GitHub Releases 承担，也是应用内置 mygo Updater 的更新源。
构建配置在仓库根的 `mygo.json`，工作流在 `.github/workflows/`。

## 版本号

- 正式版标签为 `v<major>.<minor>.<patch>`，例如 `v0.2.0`。
- 版本号只有一个来源：`version/version.go` 的 `buildVersion`，构建时用
  `-ldflags "-X api-z/version.buildVersion=<版本>"` 注入。应用的 `-version`、设置「关于」页、
  HAR creator、MCP 客户端 `clientInfo` 与对外 MCP Server 都读 `version.String()`，不写死版本。
- 发布 CI 把标签（去掉 `v`）写进 `MYGO_LDFLAGS`，并校验产物 `-version` 等于
  `api-z <版本>`；标签与二进制版本不一致会让构建失败。
- 本地 `make build` / `make run` / `make installLinux` 用 `tools/version.sh` 取
  `git describe` 的结果（最近标签，未打标签时 `0.0.0+<commit>`）；需要别的值时
  `make build VERSION=1.2.3`。
- `mygo.json` 的 `version` 只是占位（`0.0.0`）；CI 在检出副本里按标签改写，
  `make installLinux` 用 `mygo build -version` 传入，不提交版本号改动。
- 每个标签必须在 `CHANGELOG.md` 有 `## <version>` 小节；该小节会进入更新清单，显示在应用的更新窗口。

## 签名密钥

更新归档用 Ed25519 私钥签名，公钥写入 `mygo.json` 的 `updates.publicKey`，随安装包分发。
已安装应用只接受同一私钥签名的更新；私钥**绝不提交**，只放在 GitHub secret：

```sh
gh secret set MYGO_UPDATER_PRIVATE_KEY < path/to/mygo-update.key
```

当前公钥与 DB-G 的发布密钥相同，因此同一个 `MYGO_UPDATER_PRIVATE_KEY` secret 同时给两个应用签名。
要独立轮换时，用 `go tool mygo keygen` 生成新密钥，替换 `updates.publicKey` 并更新 secret；旧安装需要手动重装。

## 本地构建

开发运行（不签名更新、不会更新自己）：

```sh
make run
```

带签名更新的本地构建（产物在 `dist/`，版本取当前标签）：

```sh
MYGO_UPDATER_PRIVATE_KEY="$(cat path/to/mygo-update.key)" \
  make installLinux
```

等价的原生命令（Makefile 内部执行的就是它）：

```sh
VERSION="$(sh tools/version.sh)"
CGO_ENABLED=0 MYGO_LDFLAGS="-X api-z/version.buildVersion=$VERSION" \
  go tool mygo build -version "$VERSION" -platform linux/amd64
```

`mygo build` 生成安装包、更新归档 `api-z-<version>-<target>.tar.gz` 与
`update-<target>.json`。没有私钥时仍会构建应用，但不生成更新文件；发布 CI 要求更新文件存在。

本机构建并安装 Linux 版：

```sh
make installLinux
```

它构建 `dist/linux-amd64/` 下的 release 包，并运行生成的 `install.sh`：
应用装到 `~/.local/api-z.app`，命令链接到 `~/.local/bin/api-z`，
desktop 文件写到 `~/.local/share/applications/api-z.desktop`，图标由该文件引用。

## 发布步骤

1. 在 `CHANGELOG.md` 写好目标版本的小节，确认 `main` 已包含要发布的提交。
2. 打标签并推送：

   ```sh
   git tag v0.2.0
   git push origin v0.2.0
   ```

3. `.github/workflows/release.yml` 自动执行：
   - **draft-release**：校验标签、CHANGELOG 与 `mygo.json` 更新配置，创建草稿 Release。
   - **build**：`linux/amd64` 与 `windows/amd64` 并行，写入版本标记，
     `go tool mygo build` 构建并用 secret 签名更新，产物上传为 workflow artifact。
   - **publish**：核对安装包、更新归档、清单与安装脚本齐全后上传并发布 Release（latest）。
4. 失败时可在 Actions 里 “Re-run failed jobs”；发布前先看草稿资产。标签或 CHANGELOG 有误时，
   修正后删除并重打标签。

## 产物与更新行为

| 文件 | 说明 |
|---|---|
| `api-z-<version>-linux-amd64.tar.gz` | Linux 安装归档（含 `install.sh`），也是更新归档 |
| `api-z_<version>_amd64.deb` | Debian/Ubuntu 包；包管理器安装的版本不参与自更新 |
| `api-z-<version>-1.x86_64.rpm` | Fedora/RHEL 包 |
| `api-z-setup-<version>-amd64.exe` | Windows 每用户安装包 |
| `api-z-<version>-windows-amd64.tar.gz` | Windows 更新归档 |
| `update-linux-amd64.json` / `update-windows-amd64.json` | 签名更新清单，应用从这里检查新版本 |
| `install.sh` / `install.ps1` / `SHA256SUMS` / `PKGBUILD` | 安装与校验辅助文件 |

Linux 安装：

```sh
curl -fsSL https://github.com/Kuangcp/Api-Z/releases/latest/download/install.sh | sh
```

安装脚本把应用放到 `~/.local/api-z.app`，命令链接到 `~/.local/bin/api-z`，
desktop 文件写到 `~/.local/share/applications/api-z.desktop`，图标留在应用目录并由 desktop 文件引用。
解压归档后执行 `sh install.sh api-z-<version>-linux-amd64.tar.gz` 可离线安装；
`sh install.sh --uninstall` 只删除安装文件，保留数据目录。
从 Release 下载 tar.gz 时，需有 OpenSSL 3 才能校验签名更新。

应用启动后由 `github.com/egoist/mygo/plugins/updater/native` 在后台检查新版本；
发现更新时显示原生更新窗口，确认后下载、校验签名、替换文件并在下次启动进入新版本。
开发构建与包管理器安装的版本会明确报告更新不可用。设置「关于」页的「检查更新」可手动触发。

## 签名与平台提示

- 更新归档的签名由 `MYGO_UPDATER_PRIVATE_KEY` 完成，是自动更新的安全边界。
- 当前没有配置 Windows 代码签名证书或 macOS Developer ID；Windows SmartScreen 可能提示
  “未知发布者”，Linux 无此限制。
