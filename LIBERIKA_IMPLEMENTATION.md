# 本地 liberika 播放器接入

实现位于独立的前端源码目录 `F:\Program_works\OpenList-Frontend`。普通视频预览入口 `src/pages/home/previews/video.tsx` 优先加载 liberika；原 ArtPlayer 组件完整保存在 `art_video.tsx`。浏览器能力不足、媒体打开或播放错误时自动切回 ArtPlayer，播放器上也提供手动切换按钮。HLS/m3u8 与 strm 直接走原组件；阿里云专用视频预览仍使用原转码播放链路。

liberika 的 Web 运行时随前端一起部署在 `public/static/liberika-v0.1.8-openlist1-d55f06b3/`，目录名含 `erika_core_bg.wasm` 内容哈希前缀和本地 Web API 修订标记，用于避开 OpenList 对 `/static/` 的长期缓存。本地 Web API 增加了 `loadDanmaku(text)`，用于切换在线剧集时替换旧弹幕；对应改动也写入 `F:\Program_works\liberika-wasm-dev` 的 `index.js`、`index.d.ts`、`worker.js`。更新运行时时，应更新目录名、`liberika_video.tsx` 中的类型导入和动态导入路径。运行时包含许可证目录；其原始构建信息见 `BUILD-INFO.json`，但此文件不反映本地 Web API 修订。发布前仍应核对 MPL-2.0、第三方许可证与对应源码的提供方式。

播放器参数由控制条的“设置”按钮打开；在线弹幕的搜索与选集操作仍在播放器底部。播放器音量、字幕、硬解和弹幕显示参数保存在当前浏览器的 `localStorage`。无同目录弹幕文件且“自动匹配在线弹幕”已开启时，前端提交文件名给 `/api/danmaku/recognize`，然后搜索番剧、读取剧集、下载所选剧集弹幕，并通过 liberika `loadDanmaku` 载入。多个作品或无法确定集号时保留人工选择；也可手动搜索或使用弹弹Play 文件匹配。已启用的游客也可使用这些接口和设置页。

在线弹幕配置位于独立的“在线弹幕”侧栏，游客可进入。自动匹配开关、弹弹Play 代理 URL/令牌、AI 基础 URL/密钥/模型保存在当前浏览器 `localStorage`。页面上的“测试 AI 可用性”会向 `/api/danmaku/test-ai` 发起一次实际识别请求。未填写自定义地址时，服务端读取系统环境变量，再读取 OpenList 工作目录（其次为可执行文件目录）的 `.env`；因此服务器已配置 AI 时，浏览器可以全部留空。若另填自定义 AI 地址，必须同时填写该地址的密钥；服务器密钥不会转发到自定义地址。自定义弹幕代理地址也不会继承服务器令牌。键名见 `.env.example`。服务器 `.env` 被 Git 忽略，不能复制进前端或提交到仓库。浏览器自定义密钥仅保存在该浏览器并随请求发送到 OpenList 服务端。

本机前端构建：

```powershell
cd F:\Program_works\OpenList-Frontend
pnpm install --frozen-lockfile
pnpm build
Copy-Item -Path 'F:\Program_works\OpenList-Frontend\dist\*' -Destination 'F:\Program_works\OpenList\public\dist' -Recurse -Force
```

当前 `OpenList/public/dist` 已放入本次构建结果，但该目录被 Git 忽略。正式发布时必须使用修改后的前端源码构建并打包，不能再由后端 `build.sh` 下载上游的未经修改的 OpenList-Frontend 发布产物，否则会恢复原版播放器。前端源码目录也是单独的 Git 仓库，需要单独保存或提交更改。

已运行 `pnpm build` 和 Go 端定向测试；`pnpm lint` 只报当前上游前端已有的 Monaco、归档预览和存储表单类型错误，未报本次新增文件。AI 完成接口和弹弹Play 搜索接口已用本机配置各发起一次请求，分别返回一个模型回答和三个作品。使用 Vite 预览对本次版本目录中的入口 JS、Worker JS 和 WASM 做了 HTTP HEAD 检查，均返回 200，类型分别为 `text/javascript` 和 `application/wasm`。验收还应分别使用本地挂载和本机代理网盘文件，检查超过 8 MiB 文件的 `206`、`Content-Range`，并测试自动匹配、手动选集、字幕、换集及 ArtPlayer 回退。当前没有可用的挂载实例或测试媒体，因此这些运行时验收尚未完成。
