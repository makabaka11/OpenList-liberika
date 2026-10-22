# OpenList 接入 liberika Web 播放器：可选功能清单

> 请在想接入的功能前把 `[ ]` 改成 `[x]`。未勾选的可选功能不纳入实施范围。下文的“全功能”指 `F:\Program_works\liberika-wasm-dev` **当前 Web 构建包**公开的能力，不包含尚未导出到 Web API 的原生播放器功能。

## 结论与判断依据

**针对你的部署方式，接入可行性较高。** 你只使用本地挂载和本机代理的网盘挂载，因此可以优先采用同源代理媒体 URL，无须把第三方直链和跨域 CORS 作为主要接入目标。liberika Web 提供独立的 Canvas 播放器、音视频解封装、WebCodecs 解码、libass 字幕和 Rust 弹幕；无需把 ArtPlayer 作为它的容器。替换入口已在独立检出的 **OpenList-Frontend** 普通视频预览组件中找到，并按勾选范围实现初版；当前尚未在实际 OpenList 挂载与浏览器中完成运行时验收。实现位置和构建步骤见 `LIBERIKA_IMPLEMENTATION.md`。

可行性含义：**高**＝Web API 已直接提供，前端接线即可；**有条件**＝取决于 OpenList 地址、浏览器、部署或额外 UI；**暂不可行**＝当前 Web 包明确不支持，需扩展内核。这里的判断不是测试通过记录。

### 必须先确认的接入条件（不代表你要选择全部功能）

- [x] **拿到/指定 OpenList-Frontend 源码及 ArtPlayer 预览入口**（必需，有条件）：确认视频组件、视频列表/下一集、设置存储、路由卸载逻辑，再确定替换点。当前后端仓库找不到 ArtPlayer 代码。
- [x] **建立最小播放链路**（必需，高）：前端创建 `<canvas>`、`AudioSession`、`Player`；以 OpenList 提供的视频 URL 调用 `open`，处理 `play/pause/seek/timeupdate/ended/error`，卸载时 `destroy()`。Safari 等环境应在用户首次点击前初始化 `AudioSession`，由用户手势触发播放。
- [x] **检查本地挂载和本机代理 URL**（必需，有条件）：`Player.open(url)` 在 Worker 中直接 `fetch`。优先使用同源 `/p/` 等代理地址，分别验证两类挂载的实际预览 URL；大于 8 MiB 的文件仍需正确的 `206`、准确的 `Content-Range` 和已知总大小。若最终 URL 发生跨域跳转，才需额外处理 CORS。需要登录 Cookie 或自定义请求头的地址也需验证：当前 `Source` 只主动设置 `Range`，`open` 没有传请求头的选项。
- [x] **打包与部署完整运行时**（必需，有条件）：保持 `index.js`、Worker、两个 WASM 和相关 JS 的相对路径及许可证文件；放入前端产物的静态资源路径。OpenList 后端只显式挂载 `assets/images/streamer/static`，不能直接假定 `/liberika/` 会按文件服务。还需正确的 JS/WASM MIME、HTTPS 或 localhost、版本化缓存和 CDN/base path 适配。当前包没有 npm 发布。
- [x] **浏览器能力检测及失败提示/回退策略**（必需，有条件）：依赖 WebCodecs 音视频解码、OffscreenCanvas、WebGL2、Web Audio。遇到不支持的浏览器/编码或代理 Range 失败时，需决定提示下载、保留旧播放器作为回退，或其他处理方式；“完全替换 ArtPlayer”仍可能缩小可播放范围。
- [x] **许可证核对**（必需，有条件）：liberika 包标为 MPL-2.0，含 FFmpeg/libass/字体等第三方许可证；OpenList 本仓库为 AGPL-3.0。合并发布前应保留包内 `licenses/`、对应源码获取方式并核对分发义务。

## 可选功能：勾选你想接入的部分

### A. 媒体与基本播放

- [x] **URL 播放与换源**｜高｜`open(url)`、`close()`；只对满足上方 URL 条件的来源生效。换文件可重用同一个播放器实例。
- [ ] **本地 File/Blob 播放**｜高｜`open(fileOrBlob)`；需要前端文件选择/拖拽入口，不经过 OpenList 存储地址。
- [x] **播放、暂停、跳转、进度显示**｜高｜`play()`、`pause()`、`seek(seconds)`、`currentTime`、`timeupdate`、`ended`；要将异步状态映射到现有控制栏。
- [x] **音量控制**｜高｜`setVolume(0…1)`；静音可用音量 0 表达，需宿主保存原音量以恢复。
- [ ] **倍速播放**｜高｜`setRate(0.25…4)`；目前会改变音调。
- [x] **容器/编码扩展**｜有条件｜文档列 MP4/MOV、MKV/WebM、MPEG-TS、AVI、FLV、Ogg；H.264/HEVC、VP8/VP9/AV1、AAC/Opus/Vorbis/MP3/FLAC/ALAC 的实际可播性由浏览器 WebCodecs 决定，不可按扩展名保证。
- [x] **硬解偏好选项**｜有条件｜`open(url, { hardwareDecode })` 只能请求解码偏好，`info.hardwarePreference` 不是硬解已启用的证明。
- [x] **相关视频/下一集联动**｜有条件｜OpenList `FsGet` 会给视频返回同目录 related 项，但前端入口和交互待确认；liberika 本身不管理播放列表。

### B. 音轨、字幕与字体

- [x] **媒体信息与音轨选择**｜高｜读取 `MediaInfo.tracks`，用 `selectAudio(id|null)` 切换/关闭音轨；提供轨道名称、语言等 UI。
- [x] **内嵌 ASS/SSA 字幕**｜高｜容器内字幕与字体附件由内核自动发现和渲染；需用 `selectSubtitle(id|null)` 提供切换/关闭 UI。
- [x] **外挂 ASS/SSA、SRT、WebVTT**｜有条件｜`addSubtitle(text)` 接受文本；宿主负责发现/下载、解码文本和手动选择。外部轨道切换要由宿主保存原文再加载。复杂 VTT 排版不会保留。
- [x] **额外字体导入**｜有条件｜`addFont(name, bytes)`；需确定字体文件来源、授权和加载 UI。内嵌字体无需此项。
- [x] **字幕缩放、高清采样**｜高｜`configureSubtitles({ scale, supersampling })`；高清采样默认开启，UI 设置可选。
- [x] **章节列表与跳转**｜高｜`MediaInfo.chapters` 给标题/起止时间，宿主调用 `seek(chapter.start)`；没有章节的媒体不显示。

### C. 弹幕

- [x] **加载弹幕文件**｜有条件｜`addDanmaku(text)` 追加 Bilibili XML 或 Dandanplay JSON；宿主负责从 OpenList 同目录/其他来源发现、读取和匹配文件，内核没有自动搜索弹幕服务。
- [x] **即时本地弹幕**｜高｜`sendDanmaku(text)` 只在当前播放位置插入；若要在线发送/持久化，还需另建服务端接口。
- [x] **弹幕开关、字号、透明度**｜高｜`configureDanmaku({ enabled, fontSize, opacity })`。
- [x] **弹幕区域、持续时间、延迟、速度**｜高｜`configureDanmaku({ area, duration, delay, speed })`；延迟范围文档为 −60～60 秒。
- [x] **顶部/底部/滚动弹幕屏蔽**｜高｜`blockTop`、`blockBottom`、`blockScroll`。
- [x] **重复弹幕合并**｜高｜`mergeDuplicates`。
- [x] **弹幕高清采样**｜高｜`supersampling`，默认开启。

### D. 界面、导出、诊断

- [x] **含字幕/弹幕的 PNG 截图**｜高｜`capture(width?)` 返回 Blob；宿主实现下载/复制/分享交互。
- [ ] **全屏/画中画/投屏等界面能力**｜有条件｜全屏可由页面容器实现；当前 `Player` 公共 API 不直接提供 HTMLVideoElement 的画中画或投屏能力，后二者需要另行设计，不能按 ArtPlayer 插件直接迁移。
- [x] **播放器状态与错误提示**｜高｜`loaded`、`play`、`pause`、`playblocked`、`ended`、`error` 事件；应区分媒体读取、编码和浏览器音频授权失败。
- [ ] **性能统计/调试面板**｜高｜`stats`、`log` 事件及 `PlayerStats` 的解码、丢帧、队列、渲染数据；建议仅在调试模式呈现。
- [x] **关闭后重开与尺寸变化适配**｜高｜`close()` 后可重用实例，播放器观察 Canvas 尺寸；页面切换时保留 Canvas/实例，`destroy()` 后应创建新的 Canvas。

### E. 当前 Web 包缺失的能力：只有愿意扩展内核才勾选

- [ ] **位图字幕、内嵌非 ASS 字幕转换**｜暂不可行｜现有说明明确不支持。
- [ ] **DRM/加密流、未知长度直播**｜暂不可行｜现有 Web 包不支持，不能靠前端接线解决。
- [ ] **音视频 WASM 软解/服务端转码回退**｜暂不可行｜Web 包依赖浏览器 WebCodecs；需另建解码或转码链路。
- [ ] **HDR/EDR/Dolby Vision 输出、ArtCNN**｜暂不可行｜目前输出 SDR，文档明确不包含这些功能。
- [ ] **保音调的倍速**｜暂不可行｜当前 `setRate` 会同时改变音调。

## 已知边界与验收建议

1. 先从**本地挂载**和**本机代理网盘挂载**各选一个大于 8 MiB 的 MKV 做最小验证；检查实际 URL 是否同源，以及每次 `206` 的 `Content-Range`。对需要密码、签名、Cookie 的路径单独验证。只有出现跨域跳转时才检查 CORS。
2. 以目标浏览器分别验证 H.264/AAC、HEVC、VP9/Opus，以及内嵌 ASS/字体和外挂字幕；Chrome/Safari 的已有记录来自 liberika 文档，**不是 OpenList 接入验证**。Firefox 尚未验证。
3. 内嵌 ASS 随机跳转会预读前 5 秒；首次跳入更早开始的长字幕事件，可能暂时缺字。外部完整 ASS 没有此限制。
4. liberika 文档给出的运行时体积约 10.93 MiB 原始、4.56 MiB gzip；实际 OpenList 打包、缓存和加载速度仍需测量。每个播放器实例独占 Worker/WASM/AudioContext，避免在列表中为每个视频提前创建实例。

## 本次查阅的本地依据

- `F:\Program_works\liberika-wasm-dev\index.d.ts`、`README.md`、`WEB-GUIDE.zh.md`、`source.js`、`package.json`、`BUILD-INFO.json`
- `server/static/static.go`、`server/handles/fsread.go`、`server/handles/down.go`、`server/middlewares/down.go`、`build.sh`、`public/dist/README.md`

这份文件记录你选定的功能范围；已在独立前端源码中实施并完成构建，**尚未运行实际挂载的浏览器验收**。
