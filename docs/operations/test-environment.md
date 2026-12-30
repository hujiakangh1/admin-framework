# 测试环境部署步骤

给 IT 和运维用。目标：在一台 Windows 服务器上装好单独的测试后台，用来做金蝶、飞书、北森的联调。

全程约定：测试后台域名写作 `test.example.com`，操作时换成真实域名。命令都在**管理员 PowerShell** 里执行。

## 一、先记住三件事

1. **不要用正式后台的 Jenkins 任务发布 `dev`。** 仓库里的 Jenkinsfile 只会发布到正式环境，新建一个指向 `dev` 的任务，会把测试代码发到正式后台。测试环境只用本文的步骤。
2. **不要把正式数据库复制到测试环境。** 里面有正式的连接和已开启的流程，测试后台会用它们写正式的金蝶和领星。
3. **先不要在测试后台新建领星连接。** 领星没有测试环境，写进去的就是正式数据。

## 二、准备（安装前完成）

建议单独用一台服务器或虚拟机。必须和正式后台放在同一台时也可以，测试环境的目录、服务名、端口和数据库都不同：

| 项目 | 正式后台 | 测试后台 |
| --- | --- | --- |
| 目录 | `D:\gva` | `D:\gva-test` |
| 服务名 | `gva-server` | `gva-test-server` |
| 后端端口 | 8888 | 8890 |
| 数据库 | `gva_framework_prod` | `gva_framework_test` |
| IIS 站点 | `gva-production` | `gva-test` |

- [ ] Windows Server 2016 或以上，4 核 8 GB，D 盘空余 20 GB，时区为“(UTC+08:00) 北京”
- [ ] MySQL 8.4，只监听 `127.0.0.1`。和正式后台同一台时用现有的 MySQL，不用再装
- [ ] IIS，加装 URL Rewrite 2.1 和 Application Request Routing 3.0（ARR）
- [ ] 一个测试域名，已解析到这台服务器
- [ ] 这个域名的正式证书，已导入“本地计算机 → 个人”。自签名证书在手机飞书里打不开
- [ ] WinSW 2.12.0 的 `WinSW-x64.exe`，正式服务器上的 `D:\gva\service\gva-server-service.exe` 就是它，可以复制过来
- [ ] 开发提供的部署包 `gva-test-….zip`

放行服务器访问外网（都是 443 端口）：

| 地址 | 用途 |
| --- | --- |
| `open.feishu.cn`、`accounts.feishu.cn` | 飞书审批、研发工时登录 |
| 金蝶测试账套的地址 | 单据和基础资料 |
| `openapi.italent.cn` | 北森，做北森联调时才需要 |

```powershell
Get-TimeZone
Test-NetConnection open.feishu.cn -Port 443
Test-NetConnection accounts.feishu.cn -Port 443
```

应该看到：时区是 `China Standard Time`，两个 `TcpTestSucceeded` 都是 `True`。

防火墙只开 80 和 443。**8890 不要对外开放**，Windows 弹出是否允许 `gva-server` 通信时选“取消”。

## 三、安装

### 1. 解压并生成配置

把部署包解压，进入解压后的文件夹：

```powershell
powershell -ExecutionPolicy Bypass -File .\prepare.ps1
Copy-Item .\app D:\gva-test\app\current -Recurse
```

应该看到 `prepared: D:\gva-test`。脚本会建好目录、限制访问权限，并生成数据库密码、登录密钥和集成密钥。已经有配置时会拒绝执行，不会覆盖。

MySQL 不是 3306 端口时，第一条命令后面加 `-MysqlPort 端口`。

### 2. 建数据库

```powershell
& 'C:\Program Files\MySQL\MySQL Server 8.4\bin\mysql.exe' -u root -p -e "source D:/gva-test/config/create-database.sql"
Remove-Item D:\gva-test\config\create-database.sql
```

第一条命令会要求输入 MySQL 的 root 密码，没有报错就是成功。第二条删掉含数据库密码的文件。

### 3. 建表和管理员

```powershell
powershell -ExecutionPolicy Bypass -File .\init-db.ps1
```

按提示输入后台管理员 `admin` 的新密码，至少 12 位，不要和正式后台相同。应该看到 `database initialized`。

### 4. 安装服务

把 WinSW 复制成 `D:\gva-test\service\gva-test-server.exe`，然后执行：

```powershell
D:\gva-test\service\gva-test-server.exe install
sc.exe config gva-test-server obj= "NT AUTHORITY\LocalService"
Start-Service gva-test-server
Start-Sleep 15
Invoke-RestMethod http://127.0.0.1:8890/health
(Get-CimInstance Win32_Service -Filter "Name='gva-test-server'").StartName
```

应该看到 `ok` 和 `NT AUTHORITY\LocalService`。如果显示 `LocalSystem`，重新执行第二条命令并重启服务。

### 5. 建 IIS 站点

先看 ARR 代理有没有打开：

```powershell
Import-Module WebAdministration
$iis = 'MACHINE/WEBROOT/APPHOST'
(Get-WebConfigurationProperty -PSPath $iis -Filter 'system.webServer/proxy' -Name enabled).Value
(Get-WebConfigurationProperty -PSPath $iis -Filter 'system.webServer/rewrite/allowedServerVariables' -Name '.').Collection.name
```

- 第一项显示 `False` 时打开它。服务器上还有别的站点时，先和负责人确认：

```powershell
Set-WebConfigurationProperty -PSPath $iis -Filter 'system.webServer/proxy' -Name enabled -Value $true
```

- 列表里缺少 `HTTP_X_FORWARDED_HOST` 或 `HTTP_X_FORWARDED_PROTO` 时，缺哪个就加哪个。不加的话接口会报 500：

```powershell
Add-WebConfigurationProperty -PSPath $iis -Filter 'system.webServer/rewrite/allowedServerVariables' -Name '.' -Value @{name='HTTP_X_FORWARDED_HOST'}
Add-WebConfigurationProperty -PSPath $iis -Filter 'system.webServer/rewrite/allowedServerVariables' -Name '.' -Value @{name='HTTP_X_FORWARDED_PROTO'}
```

再建站点。先用 `Get-ChildItem Cert:\LocalMachine\My` 查到证书的指纹（Thumbprint），填进第二行：

```powershell
$domain = 'test.example.com'
$thumbprint = '证书指纹'
New-WebAppPool gva-test
Set-ItemProperty IIS:\AppPools\gva-test managedRuntimeVersion ''
New-Website -Name gva-test -PhysicalPath D:\gva-test\app\current\web -ApplicationPool gva-test -HostHeader $domain -Port 80
New-WebBinding -Name gva-test -Protocol https -Port 443 -HostHeader $domain -SslFlags 1
(Get-WebBinding -Name gva-test -Protocol https).AddSslCertificate($thumbprint, 'My')
```

## 四、验收

| 编号 | 操作 | 应该看到 | 结果 |
| --- | --- | --- | --- |
| T1 | 浏览器打开 `https://test.example.com/api/health` | 显示 `ok`，没有证书警告 | |
| T2 | 打开 `https://test.example.com/login`，用 `admin` 登录 | 菜单里有“系统集成”“研发项目”“成本管理” | |
| T3 | 在“超级管理员 → 用户管理”删除 `a303176530` | 只剩 `admin`。**这个自带账号的密码和 `admin` 相同，必须删除** | |
| T4 | 打开“系统集成”“研发项目”“成本管理”下面的每个页面 | 都能打开，没有报错；流程、自动同步、每日对账都是关闭的 | |
| T5 | 在“研发项目 → 人员和部门”添加一名人员，刷新页面 | 人员还在 | |
| T6 | 重启服务器，等两分钟后再登录 | 能登录，刚才的人员还在 | |
| T7 | 用手机打开 `https://test.example.com/timesheet` | 能打开页面。还没有配置飞书时提示不能登录是正常的 | |

全部通过后删除解压出来的文件夹，再按联调清单往下做：

- 研发工时：《integration-rd-checklist.md》，可以最先做
- 标准成本对比：《cost-trial/README.md》，由财务试用，不连金蝶
- 飞书报销、付款：《integration-feishu-checklist.md》
- 北森：《integration-it-checklist.md》第四节

## 五、更新到新版本

开发给新的部署包后，解压并进入文件夹。**不要再运行 `prepare.ps1` 和 `init-db.ps1`。**

```powershell
$time = Get-Date -Format yyyyMMdd-HHmmss
& 'C:\Program Files\MySQL\MySQL Server 8.4\bin\mysqldump.exe' -u root -p --single-transaction --result-file="D:\gva-test\backup\$time.sql" gva_framework_test
```

输入 root 密码，确认 `D:\gva-test\backup` 里有新文件而且不是空的，再继续：

```powershell
Stop-Service gva-test-server
Stop-WebAppPool gva-test
Start-Sleep 5
Rename-Item D:\gva-test\app\current "old-$time"
Copy-Item .\app D:\gva-test\app\current -Recurse
Start-Service gva-test-server
Start-WebAppPool gva-test
Start-Sleep 15
Invoke-RestMethod http://127.0.0.1:8890/health
Get-Content D:\gva-test\app\current\build-info.json
```

应该看到 `ok` 和新的版本号。新版本需要的表和菜单会在启动时自动补上。浏览器按 Ctrl+F5 刷新后再用。

**要退回旧版本时：** 停止服务和应用池，把 `current` 改名为 `bad-…`，把 `old-…` 改回 `current`，再启动。数据库不用退回。

## 六、出错时怎么查

日志在 `D:\gva-test\data\logs`：`app` 是程序日志，`service` 是服务启动日志，`init-db.log` 是建表日志。

| 现象 | 原因和处理 |
| --- | --- |
| 服务启动后马上停止 | 看 `service` 里最新的日志。`Access denied` 是数据库密码不对，`connection refused` 是 MySQL 没有启动或端口不对 |
| 日志里有“自动升级失败，服务不会启动” | 把这一行和后面的原因发给开发，先退回旧版本 |
| 页面能打开，登录时提示 502 或 404 | 后端没有启动，或 ARR 代理没有打开 |
| 登录时提示 500，日志里没有这次请求 | 第三节第 5 步的两个服务器变量没有加 |
| `init-db.ps1` 提示 8890 端口被占用 | 先执行 `Stop-Service gva-test-server` |
| `init-db.ps1` 中途失败 | 删除数据库 `gva_framework_test` 再重建同名空库，然后重新运行。只能在第一次安装时这样做 |
| 保存连接时提示缺少部署密钥 | `D:\gva-test\service\gva-test-server.xml` 里没有 `INTEGRATION_SECRET_KEY` |

## 七、密钥和备份

- 数据库密码和登录密钥在 `D:\gva-test\config\config.test.yaml`，集成密钥在 `D:\gva-test\service\gva-test-server.xml`。只有管理员和运行服务的账号能读，不要发到群里、邮件或截图。
- 集成密钥不要更换，换了以后所有连接都要重新填写凭据。
- `kingdee-smoke.exe` 和 `hr-check.exe` 要用同一个集成密钥，由运维当面设置，不要写进清单。
- 联调全部结束后，在飞书、金蝶和北森停用测试用的应用和账号。

## 八、给开发：怎样打部署包

在 Linux、macOS 或 WSL 上，切换到要部署的提交后执行：

```bash
bash deploy/test/build-package.sh
```

需要 git、go、node、pnpm 和 python3。只打包已提交的代码，不改动工作目录。zip 放在仓库旁边的 `gva-test-package`，文件名末尾是提交编号。包里没有密码和密钥。
