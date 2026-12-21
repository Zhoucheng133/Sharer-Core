# Sharer (Core)

Also available in English. Click [HERE](/documents/en.md) to view the English version of the README

## 简介

![License](https://img.shields.io/badge/License-MIT-dark_green)

这是一个用于在PC/Mac上的文件分享工具，可以将PC/Mac作为文件共享服务器

> [!NOTE]
> 你可以单独[使用](#使用)它，但是更建议使用[Sharer-App](https://github.com/Zhoucheng133/Sharer-App)(桌面端) 或者[Sharer-Mobile](https://github.com/Zhoucheng133/Sharer-Mobile)(移动端)

✅ 打包目录下载  
✅ 多文件下载  
✅ 上传本地目录  
✅ 添加访问用户名和密码  
✅ 在线预览各种常见格式  

## 目录
- [简介](#简介)
- [目录](#目录)
- [截图](#截图)
- [使用](#使用)
- [Docker 部署](#docker-部署)
- [构建](#构建)

## 截图

![截图0](demo/demo0.png)

![截图1](demo/demo1.png)

## 使用

1. 你需要前往Release页找到合适自己设备的可执行程序
2. 如果你使用的是macOS系统，在下载到本地之后需要使用这个命令允许访问这个可执行文件:
   ```bash
   chmod 777 <可执行文件的位置>
   ```
3. 之后需要通过这样的命令来运行这个程序
   ```bash
   <可执行文件位置>
   -port <端口号>
   -d <需要分享的目录位置>
   -u <用户名>
   -p <密码>
   ```
4. 执行上述命令之后会有这样的提示
   ```
   服务运行在:
   ➜ http://192.168.124.22:8081
   ➜ http://127.0.0.1:808
   ```

### 需要用户名和密码登录

例如这样:
```bash
/Users/zhoucheng/Downloads/macOS -port 8081 -d /Users/zhoucheng/Downloads -u admin -p 123456
```
端口号为`8081`  
分享位置为`/Users/zhoucheng/Downloads`  
用户名为`admin`  
密码为`123456`

### 不需要用户名和密码登录

忽略用户名和密码，这种情况下所有局域网的用户都可以直接访问而不需要用户名和密码登录，例如这样：
```bash
/Users/zhoucheng/Downloads/macOS -port 8081 -d /Users/zhoucheng/Downloads
```

端口号为`8081`  
分享位置为`/Users/zhoucheng/Downloads`  

注意只输入用户名或者只输入密码不会运行服务

## Docker 部署

镜像会推送到 Docker Hub：`zhouc1230/sharer`。容器内部固定监听 `8080`，分享目录固定挂载到 `/data`。

需要用户名和密码：

```bash
docker run -d \
  --name sharer \
  -p 8081:8080 \
  -v /host/share:/data \
  -e USERNAME=admin \
  -e PASSWORD=123456 \
  zhouc1230/sharer:latest
```

不需要用户名和密码（省略 `-e` 即可）：

```bash
docker run -d \
  --name sharer \
  -p 8081:8080 \
  -v /host/share:/data \
  zhouc1230/sharer:latest
```

- `-p <宿主端口>:8080`：把宿主端口映射到容器固定的 8080 端口
- `-v <宿主目录>:/data`：把要分享的目录挂载到容器内的 /data
- `-e USERNAME` / `-e PASSWORD`：可选，设置访问用户名和密码；只设置其中一个时服务不会启动

也可以覆盖 `PORT`（容器内监听端口）和 `SHARE_DIR`（容器内分享目录），一般不需要。

## 构建

### 准备

你需要在你的设备上安装配置好这些东西：
- bun
- go

### 生成二进制文件

1. 你需要先克隆或者下载本仓库
2. 在仓库中执行此命令下载子模块:
   ```bash
   git submodule update --init --recursive
   ```
3. 生成Web页面
   ```bash
   cd Sharer-Web
   bun run build
   ```
4. 生成二进制文件
   ```bash
   cd .. # 回到仓库根目录
   go run . # 运行程序
   go build # 打包
   ```

### 生成动态库供[Sharer-App](https://github.com/Zhoucheng133/Sharer-App)使用或二次开发

1. 你需要先克隆或者下载本仓库
2. 在仓库中执行此命令下载子模块:
   ```bash
   git submodule update --init --recursive
   ```
3. 生成Web页面
   ```bash
   cd Sharer-Web
   bun run build
   ```
4. 生成动态库
   ```bash
   cd .. # 回到仓库根目录

   #  macOS
   go build -buildmode=c-shared -ldflags="-s -w" -o build/libserver.dylib

   # Windows
   go build -buildmode=c-shared -ldflags="-s -w" -o build/libserver.dll

   # iOS
   chmod +x build_ios.sh
   ./build_ios.sh

   # Android (From Windows)
   $env:NDK_PATH=/path/to/your/android-ndk
   $env:CC="$env:NDK_PATH\toolchains\llvm\prebuilt\windows-x86_64\bin\aarch64-linux-android30-clang.cmd"
   $env:CGO_ENABLED="1"
   $env:GOOS="android"
   $env:GOARCH="arm64"
   go build -buildmode=c-shared -o build/libserver.so

   # Android (From Mac)
   export NDK_PATH=/path/to/your/android-ndk
   export CC_PATH=$NDK_PATH/toolchains/llvm/prebuilt/darwin-x86_64/bin/aarch64-linux-android30-clang
   CGO_ENABLED=1 \
   GOOS=android \
   GOARCH=arm64 \
   CC=$CC_PATH \
   go build -buildmode=c-shared -o build/libserver.so
   ```
