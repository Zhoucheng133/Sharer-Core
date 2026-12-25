# Sharer Core

[简体中文](../README.md) · [Sharer App](https://github.com/Zhoucheng133/Sharer-App) · [Sharer Mobile](https://github.com/Zhoucheng133/Sharer-Mobile)

Share a local folder in the browser. The CLI and shared library run the same Fiber service and embed the Vue application.

## Run

Choose an existing directory and replace the sample passwords.

```sh
# Anonymous read/write
./sharer-core -d ./share

# Anonymous read-only
./sharer-core --dir ./share --port 8081 --readonly

# Require login. Andy has read-only access.
./sharer-core -p 8080 -d ./share -u 'root:123456' -u 'Andy:123456:readonly'
```

| Flag | Meaning |
| --- | --- |
| `-p`, `--port` | Listening port, default 8080 |
| `-d`, `--dir` | Directory to share |
| `-u`, `--user` | Repeat for each account. Use `name:password`, `name:password:` or `name:password:readonly` |
| `-r`, `--readonly` | Force read-only access for everyone, including authenticated users |
| `--host` | Bind address, defaults to all interfaces. Use `127.0.0.1` for local access only |

**Migration** The former password flag `-p` now sets the port. Replace `-u root -p 123456` with `-u 'root:123456'`. Names must be unique. Names and passwords must be nonempty. Use JSON for passwords containing colons.

Without accounts, guests have read/write access unless global read-only mode is enabled. Configuring any account requires login. Read-only users can list, preview and download files and archives. The server enforces restrictions on uploads, folder creation, rename, copy, move and deletion. In-memory sessions use HttpOnly cookies and expire after 24 hours at most. Sign-out and server restart invalidate sessions.

Share only intended files. Hidden files remain accessible when the UI hides them. Use a trusted network or an HTTPS reverse proxy that preserves Host. Existing targets are protected against replacement. Symbolic links are omitted.

## Browser

Sort folders and files by name, date modified or size. The list API reports `modTime` in Unix milliseconds. Search and category filters apply to the current folder. Select with checkboxes, drag a selection rectangle or use Shift and Ctrl / Cmd. Right-click a selected item for group actions. Copy or move a selection by navigating to the destination and confirming. Drag items onto folders or breadcrumbs to move them.

Drop files or folders to upload. Track and cancel transfers in Uploads. Folder and multi-item downloads produce ZIP archives. Grid previews load on demand. View images, PDFs, text and code up to 1 MiB of text. Video.js playback depends on browser codec support. Preferences include system, light and dark themes, Simplified Chinese, Traditional Chinese and English.

![List](../demo/demo0.png)
![Grid](../demo/demo1.png)

[Mobile layout](../demo/mobile.png)

## Shared library

Rebuild callers against the newly generated header. The fourth argument of `StartServer` points to an integer.

```c
void StartServer(char *port, char *path, char *users, int *readonly);
int StartServices(char *port, char *path, char *users, int readonly, int services);
void StopServer(void);
```

`StartServer` starts the web interface only. `StartServices` takes both integers by value. Set `services` to 1 for Web only, 2 for WebDAV only at `/dav`, 3 for Web at the root and WebDAV at `/dav`, or 6 for WebDAV only at the root. WebDAV uses HTTP Basic with the same accounts and permissions as the web interface. WebDAV usernames cannot contain a colon.

`StartServices` returns 0 once listening, 1 if already running, -1 on initialization failure, -2 on listen failure or -3 for invalid arguments.

Pass a UTF-8 JSON array for `users`. A null pointer, empty string or `[]` enables anonymous access. Invalid input prevents startup. The optional `root` property restricts an account to an existing subdirectory relative to the shared directory.

```json
[
  { "name": "root", "password": "123456" },
  { "name": "Andy", "password": "123456", "readonly": true }
]
```

For `StartServer`, pass the address of an integer set to 0 to honor individual permissions or 1 to force read-only access. The server runs in the background. Stop it before starting again with different settings.

## Docker

> [!NOTE]
> Please note that the Docker version **does NOT** include a WebDAV deployment; if you are interested in that, please check [WebDAV Docker](https://github.com/Zhoucheng133/DAV-with-Docker)

```sh
docker run -d \
--name sharer \
-p 8081:8080 \
-v /host/share:/data \
-e SHARER_USERS='[{"name":"root","password":"123456"},{"name":"Andy","password":"123456","readonly":true}]' \
zhouc1230/sharer:latest
```

## Build

Use Go 1.26, Bun 1.4, Node.js 22.13+ and a C compiler for the shared library. Build the frontend submodule first so Go can embed its output.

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
go build -buildmode=c-shared -ldflags="-s -w" -o build/libserver.dylib .
```

Use `.so` on Linux or `.dll` on Windows. For local development, start the backend on port 3000 and run `bun run dev` inside `frontend`.
