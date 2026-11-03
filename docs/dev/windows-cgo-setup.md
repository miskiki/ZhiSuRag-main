# Windows 本机 CGO 编译环境搭建

本仓库依赖三个 CGO 库：`pg_query_go`（SQL 安全解析）、`duckdb-go`（表格分析）、`sqlite-vec`（SQLite 向量扩展），另有一个 C++ 依赖 `gojieba`（中文分词）。Windows 上缺少 GCC 时，`go build` 会报 `undefined: pg_query.Parse`。

本文记录在 Windows 10/11 x64 上从零搭好这套环境的最小步骤，全部不需要管理员权限。

## 版本基线（2026-11-02 实测）

| 组件 | 版本 | 安装位置 |
|---|---|---|
| Go | 1.26.10 windows/amd64 | `C:\Users\<user>\go-sdk\go1.26.10\go` |
| GCC / G++ | 16.2.0 (MinGW-W64 UCRT, posix-seh) | `C:\Users\<user>\mingw64` |
| SQLite 头文件 | 3.54.1（仅 `sqlite3.h` / `sqlite3ext.h`） | `C:\Users\<user>\sqlite-headers` |

Go 用 1.26.x 是为了与 `go.mod` 的 `go 1.26.0` 同小版本，避免工具链差异。GCC 必须同时提供 `g++`，因为 `gojieba` 是 C++11 代码。

## 一、安装 Go

1. 打开 https://go.dev/dl/ ，下载 `go1.26.10.windows-amd64.zip`（约 71 MB）。
2. 解压到 `C:\Users\<user>\go-sdk\go1.26.10`，得到 `...\go1.26.10\go\bin\go.exe`。
3. 把 `C:\Users\<user>\go-sdk\go1.26.10\go\bin` 加入用户级 PATH。
4. 验证：

```powershell
go version
# go version go1.26.10 windows/amd64
```

不要用 MSI 安装包装到 `C:\Program Files\Go`，那需要管理员权限，且与已有的 `%USERPROFILE%\go`（GOPATH）容易混淆。

## 二、安装 GCC（WinLibs MinGW-w64）

推荐直接下载 zip，不要用 winget。

### 2.1 下载

打开 https://github.com/brechtsanders/winlibs_mingw/releases/latest ，选择**名字里同时包含 `x86_64`、`ucrt`、且不含 `llvm`** 的那个 zip，例如：

```
winlibs-x86_64-posix-seh-gcc-16.2.0-mingw-w64ucrt-14.0.0-r3.zip   （约 263 MB）
```

为什么是这个组合：

- `x86_64` —— 与 Go 的 windows/amd64 对齐
- `ucrt` —— 现代 Windows 的 C 运行时，兼容性优于 MSVCRT
- `posix-seh` —— 异常模型，Go 的 cgo 需要
- 不含 `llvm` —— 体积少 140 MB，本仓库用不到 clang

### 2.2 解压

把 zip 解压到 `C:\Users\<user>\`，确保得到 `C:\Users\<user>\mingw64\bin\gcc.exe`。

Windows 10 1803 之后自带 bsdtar，命令行解压比资源管理器快很多：

```powershell
tar -xf .\winlibs-x86_64-posix-seh-gcc-16.2.0-mingw-w64ucrt-14.0.0-r3.zip -C C:\Users\<user>\
```

### 2.3 加入 PATH

把 `C:\Users\<user>\mingw64\bin` 加入**用户级** PATH（不是系统级，避免要管理员）。

PowerShell 安全写法（先判断再追加，不要直接覆盖）：

```powershell
$mingw = 'C:\Users\<user>\mingw64\bin'
$p = [Environment]::GetEnvironmentVariable('Path','User')
if ($p -split ';' -notcontains $mingw) {
    [Environment]::SetEnvironmentVariable('Path', $p.TrimEnd(';') + ';' + $mingw, 'User')
}
```

### 2.4 验证

**必须新开一个终端**（PATH 改动不会影响已打开的窗口）。

```powershell
gcc --version
g++ --version
```

两条都要有输出。只有 `gcc` 没有 `g++`，后面会在 `gojieba` 上报错。

## 三、补 sqlite3 头文件

Linux 上这个头由 `libsqlite3-dev` 提供（见 `docker/Dockerfile.app`），Windows 没有对应包，必须手动放。

`sqlite-vec-go-bindings` 的 `lib.go` 里有 `#include "sqlite3.h"`，编译它时找不到头就报：

```
./sqlite-vec.h:7:10: fatal error: sqlite3.h: No such file or directory
```

### 3.1 下载

从 https://www.sqlite.org/download.html 找到当前年份目录下的 `sqlite-amalgamation-*.zip`（约 3 MB）。

### 3.2 只取两个头文件

不需要 `.c`，只需要头。解压出 `sqlite3.h` 和 `sqlite3ext.h` 到 `C:\Users\<user>\sqlite-headers\`。

```powershell
# 在解压目录内
New-Item -ItemType Directory -Force C:\Users\<user>\sqlite-headers | Out-Null
Copy-Item sqlite3.h, sqlite3ext.h C:\Users\<user>\sqlite-headers\
```

## 四、配置 go env

```powershell
go env -w GOPROXY=https://goproxy.cn,direct
go env -w CGO_ENABLED=1
go env -w CGO_CFLAGS="-O2 -g -IC:/Users/<user>/sqlite-headers"
```

三点说明：

- `GOPROXY` 指向国内镜像，否则拉依赖会卡。
- `CGO_ENABLED=1` 在 Windows 上有 GCC 时是默认值，显式写上是为了排除干扰。
- `CGO_CFLAGS` 会**覆盖** Go 的默认值，所以必须把默认的 `-O2 -g` 一起写进去，否则编译优化被关掉。路径用正斜杠，GCC 能识别。

## 五、验证

分两级，先小后大。

### 5.1 单包验证（约 13 秒）

```powershell
go build ./internal/utils/
```

这个包直接依赖 `pg_query`，能过说明 GCC 和 cgo 链路都通了。之前报的 `undefined: pg_query.Parse` 就是在这里消失的。

### 5.2 完整验证（约 1 分钟，首次更久）

```powershell
go build -o $env:TEMP\zhishu-check.exe ./cmd/server/
```

成功标志：退出码 0，产物约 435 MB。

435 MB 是正常的——duckdb 是静态链接进去的。看到这么大的文件不要以为是编译出错。

## 六、错误对照表

| 报错 | 原因 | 处理 |
|---|---|---|
| `undefined: pg_query.Parse` | 没有 GCC，cgo 未生效 | 完成第二节，确认 `gcc --version` 有输出 |
| `fatal error: sqlite3.h: No such file or directory` | 缺 SQLite 头 | 完成第三节 |
| `exec: "gcc": executable file not found in %PATH%` | PATH 未生效 | 新开终端；确认 `where gcc` 能找到 |
| `gcc: error: unrecognized command-line option '-mthreads'` | 用了 MSVCRT 版却按 UCRT 参数调 | 换 UCRT 版工具链 |
| `undefined reference to std::__throw_bad_array_new_length` | GCC 版本过旧，与预编译 C++ 库不匹配 | 用 13 以上版本 |
| 链接阶段 `cannot find -lstdc++` | 装的是精简版（只有 gcc 没有 g++） | 重装完整包，确认有 `g++.exe` |

## 七、已知坑

**1. 不要用 winget 装 WinLibs**

`winget install BrechtSanders.WinLibs.POSIX.UCRT` 下载 263 MB 只要几十秒，但解压 1.2 万个文件会卡住十几分钟甚至更久（实测 18 分钟无进展）。直接下 zip 用 `tar -xf` 解压，全程不到一分钟。

**2. 下载走代理容易中断**

GitHub Release 的下载在部分网络下会 `schannel: server closed abruptly`，`curl -C -` 续传也可能失败。可行的做法是走本地代理并强制 HTTP/1.1：

```powershell
curl -L --http1.1 -x http://127.0.0.1:7897 -o winlibs.zip "<下载地址>"
```

**3. PATH 改动对已开终端无效**

每次改完 PATH 都要新开窗口，这是最容易误判"没装上"的原因。

**4. 首次编译慢是正常的**

duckdb 和 gojieba 都是大块 C/C++ 代码，首次 `go build ./cmd/server/` 在本机约 1 分钟（有缓存后更快）。CI 或 Docker 里受 CPU 限制可能更久。

## 八、这套环境的边界

配好之后本地可以做：

- `go build ./...` 完整编译
- `go test ./internal/...` 跑单元测试
- `gofmt`、`go vet`

仍然建议在 Docker 里做的：

- 涉及 docreader 的集成测试（需要 gRPC 服务）
- 发布构建（`docker/Dockerfile.app` 用的是 Linux 工具链，产物才和线上一致）

Windows 本地产物是 `.exe`，不能直接替换容器里的 Linux 二进制，仅用于本地验证。
