# Sharer Core

[English](documents/en.md) · [Sharer App](https://github.com/Zhoucheng133/Sharer-App) · [Sharer Mobile](https://github.com/Zhoucheng133/Sharer-Mobile)

Sharer 把本机目录共享给浏览器。命令行程序和动态库共用 Fiber 服务，内嵌 Vue 前端。运行时无需单独部署网页。

## 启动服务

在终端进入程序所在目录，macOS 和 Linux 如有需要先执行 `chmod +x ./sharer-core`。

```sh
# 匿名读写
./sharer-core -d ./share

# 匿名只读
./sharer-core --dir ./share --port 8081 --readonly

# root 可读写，Andy 只读
./sharer-core -p 8080 -d ./share -u 'root:123456' -u 'Andy:123456:readonly'

# 两个账号都只能读取
./sharer-core --port 8080 --dir ./share --user 'root:123456' --user 'Andy:123456:readonly' --readonly
```

请使用已存在的目录，运行前替换示例密码。打开终端打印的地址即可浏览。默认监听所有网卡，只在本机使用时可加 `--host 127.0.0.1`。

| 参数 | 说明 |
| --- | --- |
| `-p`、`--port` | 端口，默认 8080 |
| `-d`、`--dir` | 映射目录 |
| `-u`、`--user` | 每个用户传一次，格式为 `用户名:密码`、`用户名:密码:` 或 `用户名:密码:readonly` |
| `-r`、`--readonly` | 强制所有访问者只读，优先于账号设置。也接受 `-readonly` |
| `--host` | 指定监听地址 |

**升级提示** 旧版的 `-p` 表示密码，新版用于端口。请把旧的 `-u root -p 123456` 改为 `-u 'root:123456'`。用户名不能重复，用户名和密码不能为空。命令行中冒号用于分隔字段，包含冒号的密码可通过 JSON 传入。

- 不配置用户时允许匿名访问，默认可读写。只要配置了用户，就必须登录。
- 只读允许列出、预览和下载文件或 ZIP 包。服务端会拒绝上传、新建目录、重命名、复制、移动和删除。
- 登录后使用服务端内存 Session 和 HttpOnly Cookie，最长有效期 24 小时。退出或重启服务后须重新登录。客户端不需要传 JWT。
- 分享内容包括点号开头的隐藏文件。界面开关只影响显示。请只共享打算开放的目录，使用可信网络或配置 HTTPS 反向代理并保留 Host。
- 上传、复制、移动或重命名遇到同名目标时返回冲突，不会替换已有文件。符号链接不在文件列表中显示。

## 网页操作

点击列名可按名称、修改日期或大小切换排序，文件夹排在前面。列表接口的 `modTime` 表示 Unix 毫秒时间戳。搜索和类型筛选仅作用于当前目录。

勾选、框选，或配合 Shift、Ctrl / ⌘ 多选。右键点击已选项目会操作整组选项。复制或移动后，打开目标目录并确认，或直接拖到文件夹和路径栏。目录和多选项目下载为 ZIP。右键点击空白区域可刷新、新建目录或上传。

网格按需加载预览。可查看图片、PDF、文本和代码，文本预览最多显示前 1 MiB。音视频由 Video.js 播放，格式支持取决于浏览器。上传记录可查看进度和取消任务。偏好设置支持自动、浅色、深色和简体中文、繁體中文、English。

![浅色列表](demo/demo0.png)

![深色网格](demo/demo1.png)

[查看移动端截图](demo/mobile.png)

## 动态库

请使用本次构建生成的头文件。

```c
void StartServer(char *port, char *path, char *users, int *readonly);
int StartServices(char *port, char *path, char *users, int readonly, int services);
void StopServer(void);
```

`StartServer` 继续只启动网页服务。`StartServices` 按值接收 `readonly` 和 `services`，后者取 1 只启用网页，取 2 只启用 WebDAV，取 3 同时启用。网页使用根地址，WebDAV 使用同一端口的 `/dav`，通过 HTTP Basic 使用同一组账号和读写权限。启用 WebDAV 时用户名不能含英文冒号。

`StartServices` 返回 0 表示已监听，1 表示服务已运行，-1 表示初始化失败，-2 表示监听失败，-3 表示参数无效。

`users` 为 UTF-8 JSON 数组，传 `NULL`、空字符串或 `[]` 时允许匿名访问。非法 JSON 或无效账号会阻止启动。可选的 `root` 将账号限制在映射目录下已有的相对目录中，默认使用整个映射目录。

```json
[
  { "name": "root", "password": "123456" },
  { "name": "Andy", "password": "123456", "readonly": true }
]
```

`StartServer` 的 `readonly` 指向整数，0 遵循账号权限，1 强制所有访问者只读。传入参数会在调用时读取。启动后服务在后台运行，重复启动会被忽略。更换配置时先调用 `StopServer()`。

```c
#include "libserver.h"

void start_share(void) {
    int readonly = 0;
    char users[] = "[{\"name\":\"root\",\"password\":\"123456\"},"
                   "{\"name\":\"Andy\",\"password\":\"123456\",\"readonly\":true}]";
    StartServer("8080", "/data", users, &readonly);
}
```

## 环境变量和 Docker

可用 `PORT`、`SHARE_DIR`、`SHARE_HOST` 和 `READONLY` 设置默认值。用户配置优先顺序为命令行的 `-u`、`SHARER_USERS` JSON 数组、原有单账号 `USERNAME` 和 `PASSWORD`。示例使用本地构建的镜像。

```sh
git submodule update --init --recursive
docker build -t sharer-core .
docker run --rm -p 8081:8080 -v /host/share:/data \
  -e SHARER_USERS='[{"name":"root","password":"123456"},{"name":"Andy","password":"123456","readonly":true}]' \
  sharer-core
```

## 从源码构建

需要 Go 1.26、Bun 1.4 和 Node.js 22.13+。动态库还需要 C 编译器。前端是 Git 子模块，须先构建 `frontend/dist`，后端会将它嵌入产物。

```sh
git submodule update --init --recursive
cd frontend
bun install --frozen-lockfile
bun test
bun run build
cd ..
go test ./...
mkdir -p build
go build -o build/sharer-core .

# 根据当前平台选择动态库后缀
go build -buildmode=c-shared -ldflags="-s -w" -o build/libserver.dylib .
# Linux 用 libserver.so，Windows 用 libserver.dll

# Android (From Windows)
$env:NDK_PATH=/path/to/your/android-ndk
$env:CC="$env:NDK_PATH\toolchains\llvm\prebuilt\windows-x86_64\bin\aarch64-linux-android30-clang.cmd"
$env:CGO_ENABLED="1"
$env:GOOS="android"
$env:GOARCH="arm64"
go build -buildmode=c-shared -o build/libserver.so

# Android (From Mac)
export NDK_PATH=/Users/zhoucheng/Library/Android/sdk/ndk/28.2.13676358
export CC_PATH=$NDK_PATH/toolchains/llvm/prebuilt/darwin-x86_64/bin/aarch64-linux-android30-clang
CGO_ENABLED=1 \
GOOS=android \
GOARCH=arm64 \
CC=$CC_PATH \
go build -buildmode=c-shared -o build/libserver.so
```

开发时运行 `./build/sharer-core --host 127.0.0.1 -p 3000 -d ./share`，再在 `frontend` 目录执行 `bun run dev`。Vite 将 `/api` 代理至本机 3000 端口。