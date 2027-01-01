# 通过 sub2api 调用 Kling API

更新于 2027-01-01。本文针对当前部署的二开 sub2api，以及其后面的 kling-multi 账号池反代。以第三方应用调用视频生成为主。

## 1. 调用地址与密钥

调用链：

```text
你的程序 → sub2api → kling-multi → Kling 网页通道 / 官方 CLI
           8080        8020
```

| 项目 | 当前使用方式 |
| --- | --- |
| sub2api 服务地址 | `https://api.example.com`，已有站点域名时可换成对应域名 |
| Kling 接口前缀 | `/kling/v1` |
| 客户端凭据 | 在 **sub2api 的 API Key 页面**创建、绑定 Kling 分组的用户 API Key |
| 请求头 | `Authorization: Bearer <SUB2API_API_KEY>` |
| 请求格式 | 生成使用 `application/json`，上传使用原始媒体字节 |

调用方直接使用 sub2api API Key。sub2api 负责生成上游 Kling JWT；不需要给调用方提供 Kling Access Key / Secret Key、账号密码、CLI 授权文件或反代管理 Key。

下面所有示例中，`SUB2API_URL` **仅填站点根地址**，不包含 `/kling` 或 `/v1`，完整接口路径由示例拼接。

```bash
export SUB2API_URL='https://api.example.com'
export SUB2API_API_KEY='替换成你在sub2api创建的API_Key'
```

业务程序应在自己的服务端保存 API Key。

### 管理员需要先配置什么

1. 在 sub2api 创建平台为 **Kling** 的上游账号，Base URL 填 `http://kling-relay:8020`。
2. 上游账号凭据使用反代的 `Access Key|Secret Key`，由管理员保存；这串值不是发给下游用户的 API Key。
3. 将该账号加入 Kling 分组，开启该分组的生图权限开关。当前实现也通过这个开关控制视频生成权限。
4. 按实际能力同步并放行模型，配置视频模型价格、分辨率档位和分组倍率。没有价格的模型和分辨率会在提交前被拒绝（`kling_video_price_required`，见第 10 节）。
5. 用户创建 API Key 并绑定该 Kling 分组，确保额度、订阅或余额满足调用条件。

外部调用的分组由 API Key 决定。`X-Video-Studio-Group` 是网页工作台选择分组的机制，不能用它替换普通 API Key 的分组绑定。

## 2. 最小调用流程

1. POST 提交一次任务，保存返回的 `data.task_id`。
2. 每隔 5–10 秒，用同一 API Key 查询对应任务。
3. 当 `data.task_status` 为 `succeed` 时，读取 `data.task_result.videos[].url`。
4. 下载并保存视频结果。

提交成功只表示取得任务回执，视频生成仍然是异步的。提交接口自身需要等待上游接单、素材准备等步骤，示例设置了 180 秒 HTTP 超时。

### 2.1 创建一个 3 秒 Flash 视频

先保存请求正文，后续也方便核对业务记录：

```bash
cat > request.json <<'JSON'
{
  "model_name": "kling-v4-flash",
  "prompt": "一只橘猫坐在窗边，镜头缓慢推进，自然光，动作平稳",
  "duration": 3,
  "mode": "std",
  "resolution": "720p",
  "aspect_ratio": "16:9",
  "sound": "off",
  "channel": "auto"
}
JSON

# 每个新任务创建一个新编号，并将其与请求正文一起保存在你的业务记录中。
REQUEST_KEY="$(python3 -c 'import uuid; print(uuid.uuid4())')"
printf '%s\n' "$REQUEST_KEY" > request-key.txt

curl --fail-with-body --silent --show-error \
  --connect-timeout 10 --max-time 180 \
  "$SUB2API_URL/kling/v1/videos/text2video" \
  -H "Authorization: Bearer $SUB2API_API_KEY" \
  -H 'Content-Type: application/json' \
  -H "Idempotency-Key: $REQUEST_KEY" \
  --data-binary @request.json \
  --output submit-response.json

cat submit-response.json
```

成功响应示意，编号和时间为示例值：

```json
{
  "code": 0,
  "message": "",
  "request_id": "example-request-id",
  "data": {
    "task_id": "example-task-id",
    "task_status": "submitted",
    "task_status_msg": "",
    "created_at": 1795046400000,
    "updated_at": 1795046400000,
    "task_result": {"videos": []}
  }
}
```

保存的是 **`data.task_id`**，顶层 `request_id` 用于请求排查，不能代替任务编号。

### 2.2 查询任务

```bash
TASK_ID="$(python3 -c 'import json; print(json.load(open("submit-response.json"))["data"]["task_id"])')"

curl --fail-with-body --silent --show-error \
  --connect-timeout 10 --max-time 60 \
  "$SUB2API_URL/kling/v1/videos/text2video/$TASK_ID" \
  -H "Authorization: Bearer $SUB2API_API_KEY"
```

图生视频的任务使用 `/kling/v1/videos/image2video/{task_id}` 查询。建议在自己的业务记录中同时保存创建接口种类、任务编号、API Key 标识和所属分组。

生成成功的 `data` 示意：

```json
{
  "task_id": "example-task-id",
  "task_status": "succeed",
  "task_status_msg": "",
  "created_at": 1795046400000,
  "updated_at": 1795046460000,
  "task_result": {
    "videos": [
      {
        "id": "example-video-id",
        "url": "https://your-video-cdn.example.com/result.mp4",
        "duration": "3"
      }
    ]
  }
}
```

`task_result.videos` 是数组，按数组读取。结果 URL 应及时下载保存，不应当作永久素材地址。

```bash
VIDEO_URL='替换成task_result.videos中的真实url'
curl --fail --location --output result.mp4 "$VIDEO_URL"
```

下载结果 CDN 链接时，无需附带 sub2api API Key。

## 3. 当前可用的接口

本节均以 sub2api 根地址为起点。

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| GET | `/kling/v1/models` | 查询分组可用的上游模型和工具能力 |
| POST | `/kling/v1/reference-media` | 上传单个本地音视频，同步读取 `data.url` |
| POST | `/kling/v1/videos/motion-control` | 驱动视频或动作库编号 |
| GET | `/kling/v1/videos/{task_id}` | 通用视频查询 |
| POST | `/kling/v1/images/image2image`、`/kling/v1/images/text2image` | 图生图、文生图 |
| GET | `/kling/v1/images/{task_id}` | 通用图片查询 |
| POST | `/kling/v1/videos/text2video` | 文生视频 |
| POST | `/kling/v1/videos/image2video` | 首尾帧、关键帧或全能参考视频 |
| GET | `/kling/v1/videos/text2video/{task_id}` | 查询文生视频 |
| GET | `/kling/v1/videos/image2video/{task_id}` | 查询图生视频/全能参考视频 |
| POST | `/kling/v1/videos/draft-to-video` | 把 4.5 的 480p 草稿升级为 1080p 成片，见第 4 节「Kling 4.5 Preview」 |
| GET | `/kling/v1/videos/draft-to-video/{task_id}` | 查询草稿升级任务 |
| POST | `/kling/v1/images/generations` | 图像生成，需配置对应图像模型与权限 |
| GET | `/kling/v1/images/generations/{task_id}` | 查询图像任务 |

注意以下路径区别：

- 不要将 sub2api 路径写成反代直连的 `/v1/videos/text2video`，应加上 `/kling` 前缀。
- Kling 分组的 API Key 也可以用 sub2api 的 `POST /v1/videos` 生成视频。正文用 `model` 字段，不能同时传 `model_name`；参数按网页视频台的模型能力校验，比 `/kling/v1` 更严。回执和查询结果是统一格式的 `id`、`status`、`outputs[]`：用 `GET /v1/videos/{id}` 查询，用 `GET /v1/videos/{id}/content?index=N` 下载第 N 条输出（从 0 开始）。4.5 的差异见第 4 节「Kling 4.5 Preview」。
- 不要把 Kling 生成请求发到 `/v1/chat/completions`。
- 传统视频和图片任务也可以按类型查询。原生 `data.id` 使用 `/kling/v1/tasks?task_ids=...`。

模型目录的请求示例：

```bash
curl --fail-with-body --silent --show-error \
  "$SUB2API_URL/kling/v1/models" \
  -H "Authorization: Bearer $SUB2API_API_KEY"
```

这个接口返回 OpenAI 风格的 `{"object":"list","data":[...]}` 模型目录。网关按中继账号缓存上游声明 60 秒，应用账号映射及分组白名单。可查看 `capabilities.tools` 和 `capabilities.by_tool`，具体组合仍需满足分组价格、可用会员和实际接单账号的条件。目录暂不可用时返回 503。统一视频目录 `GET /v1/video-models` 另按可计费档位过滤。

### 上传本地音视频

单次发送一个非空文件，最多 30 MiB。MP4 用 `video/mp4`，MOV 用 `video/quicktime`，MP3 用 `audio/mpeg`，WAV 用 `audio/wav` 或 `audio/x-wav`。请直接发送带 Content-Length 的原始字节，不要使用 JSON、multipart、压缩或分块传输。

```bash
curl --fail-with-body -sS "$SUB2API_URL/kling/v1/reference-media" \
  -H "Authorization: Bearer $SUB2API_API_KEY" \
  -H 'Content-Type: video/mp4' --data-binary @motion.mp4

curl --fail-with-body -sS "$SUB2API_URL/kling/v1/reference-media" \
  -H "Authorization: Bearer $SUB2API_API_KEY" \
  -H 'Content-Type: audio/mpeg' --data-binary @ambience.mp3
```

```json
{"code":0,"message":"","request_id":"example","data":{"kind":"video","url":"https://your-cdn.example.com/motion.mp4"}}
```

保留 `data.url` 的完整查询参数。将它填入 4.0 全能参考的 `reference_media` 中 `video_1`、`audio_1` 的 `url`，或者将视频链接作为动作控制的 `video_url`。上传本身不创建任务，不需要幂等键或轮询。生成时使用新的幂等键并保存正文，重试时使用原链接和原键。上传需要上游已登录的 CLI 账号。缺少长度返回 411，空文件或超限返回 413，格式不符返回 415。工作台使用登录态接口 `POST /api/v1/video-studio/kling/reference-media?model=kling-v4` 和分组头。即梦仍用独立的 `/dreamina/v1/assets`。

### 4.0、Flash 与图片专用入口

下表中的路径均追加在 `/kling/v1` 后。每个视频创建路径的末尾可填 `kling-4.0` 或 `kling-4.0-flash`；4.5 Preview 的专用入口见第 4 节「Kling 4.5 Preview」。专用入口以 `contents`、`settings` 描述素材和输出，返回 `data.id`。普通 `/videos/...` 的创建回执仍使用 `data.task_id`。

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| POST | `/text-to-video/{版本}` | 文生视频 |
| POST | `/image-to-video/{版本}` | 按首尾帧生成视频 |
| POST | `/omni-video/{版本}` | 全能参考视频 |
| POST | `/image-generation/kling-4.0` | Image 4.0 单图或连贯组图 |
| GET | `/tasks/{ID}` | 查询上述专用入口的任务 |
| GET | `/tasks?task_ids={ID1},{ID2}` | 最多查询 100 项。每项均须属于当前 Key 和分组，结果按请求顺序放在 `data[]` 中 |

**3 秒 Flash 全能参考**。POST `/kling/v1/omni-video/kling-4.0-flash`：

```json
{
  "contents": [
    {"type":"prompt","text":"让 @Image1 中的景物随风缓缓摆动"},
    {"type":"refer_image","id":"Image1","url":"https://your-cdn.example.com/scene.jpg"}
  ],
  "settings":{"duration":3,"resolution":"720p","aspect_ratio":"16:9"}
}
```

视频参考条目使用 `type: "feature_video"`，URL 必须可以直接获取媒体。网关先核验视频时长，单个 3–30 秒，合计不超过 30 秒。普通接口也可继续使用本文第 5 节的 `video_mode: "reference"`。

**Image 4.0**。POST `/kling/v1/image-generation/kling-4.0`：

```json
{
  "contents":[{"type":"prompt","text":"一只白色陶瓷茶杯，柔和窗光，产品摄影"}],
  "settings":{"resolution":"2k","aspect_ratio":"1:1","result_type":"single","n":1}
}
```

`single` 使用 `n`，默认一张。连贯组图传 `result_type: "series"` 和 `series_amount`，例如 `3`。当前账号 CLI 声明每任务最多 9 张。传统 `/images/generations` 也接受 `model_name: "kling-image-v4_0"`。图像按请求张数记账，`8k` 的使用日志保存实际请求尺寸 `8K`，结算使用现有最高图像档（4K+）。管理员需设置该分组的 4K 图像价格，或配置 `kling-image-v4_0-8k` 图像模型价格（按次默认价或 `4K` 档）。两者均未配置时，网关在提交前返回 `kling_8k_price_required`。

### 动作控制与主体库

动作控制使用 `POST /kling/v1/videos/motion-control`，原任务用 `GET /kling/v1/videos/motion-control/{task_id}` 查询。当前支持 `kling-v2-6`、`kling-v3`，提供公开可下载的驱动视频和人物图片。例如：

```json
{
  "model_name":"kling-v3",
  "image_url":"https://your-cdn.example.com/person.jpg",
  "video_url":"https://your-cdn.example.com/motion.mp4",
  "character_orientation":"video",
  "resolution":"720p",
  "keep_original_sound":false
}
```

也可删除 `video_url`，改用 `"motion_id":"已保存的动作编号"`。动作库使用单中继分组，按编号核验可灵返回的毫秒时长并绑定来源账号。无法确认时长、动作缺失或编号重复时拒绝生成。不要提交自报时长。统一接口 `POST /v1/videos` 使用 `model` 替换 `model_name`，增加 `"video_mode":"motion"`，查询及下载保留完整 `klingmotion:` 前缀。

计费时长为服务端核验的动作视频时长向上取整。`character_orientation: "image"` 的源视频长度为 3–10 秒，`"video"` 为 3–30.5 秒。片长由源视频决定。此处不叠加普通视频默认输出秒数。

图片主体库使用 `GET/POST /kling/v1/elements` 和 `GET/PATCH/DELETE /kling/v1/elements/{el-UUID}`。创建可传 `name`、`description`、`tags`、`cover` 和 `secondary`。后续使用创建回执中的不透明主体 ID 和同一把 sub2api Key。传统生成请求用 `elements: [{"id":"el-…","bindName":"Alice"}]`；专用入口的主体素材用 `type: "element"`、`id`（提示词引用名称）及 `element_id`（主体库 ID）。主体库操作和绑定主体的生成请求要求分组配置一个 Kling 中继账号。调用身份由网关按用户、API Key 与分组签发。视频主体创建时用 `video` 替代 `cover` 和 `secondary`。网关先核验视频可下载及有效时长。视频生成前按当前调用方的主体库再次核验，参考时长和其他视频输入一起向上取整。

## 4. 视频模型与参数

建议显式传 `model_name`。传统视频接口省略它时仍默认 `kling-v1`，不适合作为当前项目的默认调用方式。这里使用的是 Kling 的 `model_name` 字段，不是 OpenAI 的 `model` 字段。

| 常用模型 | 说明 | 当前参考时长 |
| --- | --- | --- |
| `kling-v4-flash` | 4.0 Flash；建议先用 `3 秒 + std + 720p` 接通流程 | 3–20 秒 |
| `kling-v4` | 4.0；支持首尾帧及全能参考，取决于通道 | 3–30 秒 |
| `kling-v4-5-preview` | 4.5 Preview；没有 std/pro 开关，480p 草稿或 1080p，始终生成原生音频，见本节「Kling 4.5 Preview」 | 3–45 秒 |
| `kling-v3-omni` | 3.0 Omni；素材组合、音频和分辨率有额外限制 | 3–15 秒 |
| `kling-v3` | 3.0；由账号实际通道能力决定是否可用 | 3–15 秒 |

以上为当前项目能力快照。实际上游、账号权限和通道声明可能进一步缩小支持范围；以实际返回为准。

| 字段 | 类型 | 使用方式 |
| --- | --- | --- |
| `model_name` | string | 显式填写上述模型 ID |
| `prompt` | string | 文生视频必填，图生视频也建议填写；4.0 长提示词上限由模型和通道判定 |
| `duration` | integer / string | 正整数秒数，例如 `3` 或 `"3"`，默认 5 |
| `mode` | string | `std` / `pro`，默认 `std`；Flash 用 `std`；4.5 没有这个开关，传 `pro` 返回 400 |
| `resolution` | string | `720p` / `1080p` / `4k`，由模型和通道限制；Flash 当前用 `720p`；4.5 只接受 `480p` / `1080p`，默认 `480p`；省略时按模型的默认分辨率计费并转发，见第 7 节 |
| `aspect_ratio` | string | 文生视频如 `16:9`、`9:16`、`1:1`；首尾帧可省略；全能参考的 `auto` 需要图像或视频素材 |
| `sound` | string | `on` / `off`；示例默认关闭生成音频。4.0 和 4.0 Flash 的文生、首尾帧视频以及 4.5 都是原生音频，无法保证静音，传 `off` 会得到一条警告 |
| `enable_audio` | boolean | 音频开关的另一种写法；与 `sound` 同传时必须一致 |
| `channel` | string | `auto` / `browser` / `paid`，建议使用 `auto` |
| `image` | string | 普通首帧 URL 或图片 Base64，用于 `image2video` |
| `image_tail` | string | 普通尾帧；不要默认 Flash 也支持尾帧 |
| `video_mode` | string | `frames` / `reference`；全能参考必填 `reference` |
| `reference_images` | array | 图片槽位 `{name,url}` 数组，与 `image` / `image_tail` 二选一 |
| `reference_media` | array | 全能参考的视频、音频槽位 `{name,url}` |
| `keep_original_sound` | boolean | 保留参考视频原声，要求有视频素材，且不能同时生成音频 |
| `prefer_multi_shots` | boolean | 智能分镜；网页 4.0 / Flash 全能参考当前需要 `true` |
| `negative_prompt` | string | 负向提示词，可选，模型支持时才传 |
| `cfg_scale` | number | 0–1，可选，模型支持时才传 |

`mode: pro` 不要和 `720p` 组合；需要专业模式时选择支持它的模型及匹配的分辨率。没有明确需求时，先使用示例的 `std + 720p`。

### Kling 4.5 Preview

`model_name` 填 `kling-v4-5-preview`。反代和统一接口也接受别名 `kling-4-5`、`kling-v4-5`、`kling-4.5`、`kling-v4.5` 和 `kling-video-v4_5_preview`，sub2api 对这些别名统一按 `kling-v4-5-preview` 查价和记账。4.5 有三种调用方式：`/kling/v1/videos/text2video` 和 `/kling/v1/videos/image2video` 传统接口、下文的 4.5 专用入口，以及第 3 节介绍的 `/v1/videos`。

| 参数 | 4.5 的取值 |
| --- | --- |
| `duration` | 3–45 的整数秒，默认 5 |
| `resolution` | `480p`（草稿，默认）或 `1080p` |
| `aspect_ratio` | `auto`、`21:9`、`16:9`、`4:3`、`1:1`、`3:4`、`9:16`。文生视频默认 `16:9`；图生视频默认沿用首帧比例，也可以指定 |
| `mode` | 没有 std/pro。`std` 会被忽略；`pro` 在预留余额前返回 400 |
| `sound` / `enable_audio` | 可以传，但 4.5 始终生成原生音频。传 `off` / `false` 时，任务数据的 `warnings[]` 会提示无法静音 |
| `video_count` | 1–4，默认 1。大于 1 需要会员账号，否则返回 403（code 1103）。每条输出都计费 |
| `image` / `image_tail` | 首帧和尾帧。短边至少 300 px，首帧宽高比须在 0.4–2.5 之间，否则返回 400；Base64 WebP 返回 400 |

提示词上限取决于入口：

- `/kling/v1` 的传统接口和 4.5 专用入口不检查长度，原样转发；反代接受最多 126 KiB 的 UTF-8 文本。
- `/v1/videos` 和网页视频台最多 40000 个字符。
- 图生视频提供首帧时，提示词可以为空。

**多图参考**。在网页视频台选「图生视频」→「多图参考」，依次添加 2–9 张 PNG 或 JPEG。网页会转换 WebP。网关把图片拼成一张首帧，成片开头可能短暂出现拼图。请写提示词，可以用 `<<<image_1>>>` 指代第一张图。不能和首尾帧、视频或音频参考混用。

统一接口向 `POST /v1/videos` 发送以下请求。传统接口改用 `model_name`，专用入口在 `contents` 中放 `refer_image` 条目。

```json
{
  "model": "kling-4-5",
  "video_mode": "reference",
  "reference_images": [
    {"name": "image_1", "url": "https://example.com/actor.png"},
    {"name": "image_2", "url": "https://example.com/garden.jpg"}
  ],
  "prompt": "<<<image_1>>> 中的人穿过 <<<image_2>>> 中的花园，脚步声渐远",
  "duration": 8,
  "resolution": "480p",
  "video_count": 2
}
```

传统接口示例，POST `/kling/v1/videos/text2video`：

```json
{
  "model_name": "kling-v4-5-preview",
  "prompt": "雨后的街道，霓虹灯倒映在积水里，镜头缓慢前移",
  "duration": 5,
  "resolution": "480p",
  "aspect_ratio": "16:9",
  "video_count": 1
}
```

`/v1/videos` 使用同样的参数，只把 `model_name` 换成 `model`。

**4.5 专用入口**。路径追加在 `/kling/v1` 后：

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| POST | `/text-to-video/kling-4.5-preview` | 文生视频 |
| POST | `/image-to-video/kling-4.5-preview` | 用首帧、尾帧或参考图生成视频 |
| POST | `/draft-to-video/kling-4.5-preview` | 把 480p 草稿升级为 1080p 成片 |
| GET | `/tasks/{ID}`、`/tasks?task_ids={ID1},{ID2}` | 查询，一次最多 100 项 |

```json
{
  "prompt": "海边的灯塔，夜里灯光缓缓旋转，镜头慢慢拉远",
  "contents": [{"type": "first_frame", "url": "https://your-cdn.example.com/lighthouse.jpg"}],
  "settings": {"duration": 5, "resolution": "480p", "n": 1}
}
```

- `contents` 可省略。条目为 `{"type": "first_frame" | "last_frame" | "refer_image", "url": "…"}`，可带 `id`。
- `settings.duration` 为 3–45（默认 5），`settings.resolution` 为 `480p` / `1080p`（默认 `480p`），`settings.aspect_ratio` 为 `adaptive`、`auto` 或上表中的比例（默认 `auto`，带帧时沿用帧的比例），`settings.n` 为 1–4（默认 1）。
- `options` 可带 `external_task_id` 和 `watermark_info: {"enabled": true}`；非空的 `options.callback_url` 返回 400。
- 回执和查询格式与 4.0 专用入口相同：创建返回 `data.id`，结果在 `data[].outputs`。

**草稿升级**。480p 的 4.5 任务完成后，每条输出都是一个草稿，可以升级为 1080p 成片。`draft_id` 为 `<task_id>-<index>`，取自 `task_result.videos[].id`（专用入口和统一接口为 `outputs[].id`）。

- 统一接口向 `POST /v1/videos` 发送 `{"model":"kling-v4-5-preview","draft_id":"example-task-id-0"}`。可选填 `"resolution":"1080p"`，不可同时传提示词、素材、时长或条数。用回执中的完整 `id` 查询和下载，保留 `klingdraft:` 前缀。
- 网页视频台在每条样片旁显示到期时间。原分组提供 1080p 单价时，可点「升级到 1080p」核对预估费用后提交。多条任务可逐条选择。

- 专用入口：POST `/kling/v1/draft-to-video/kling-4.5-preview`，正文 `{"draft_id": "example-task-id-0", "settings": {"resolution": "1080p"}}`，`settings` 和 `options` 可省略；用 `/kling/v1/tasks` 查询。
- 传统写法：POST `/kling/v1/videos/draft-to-video`，正文 `{"draft_id": "example-task-id-0"}`；用 GET `/kling/v1/videos/draft-to-video/{task_id}` 查询。

各入口遵循相同规则。

- sub2api 把升级请求发给创建草稿的反代账号，也就是草稿任务绑定的账号。该账号必须是会员，否则返回 403（code 1103）。
- 只有创建草稿的 API Key 能升级；同一用户的其他 API Key 得到 404。
- 反代在草稿完成后 14 天内接受升级，期限见输出的 `expires_at`（Unix 毫秒）。sub2api 把 480p 的 4.5 任务与账号的绑定保留 15 天，覆盖这个期限；其他任务的绑定默认保留 24 小时。
- 按 `kling-v4-5-preview`、1080p、草稿时长和 1 条输出计费，每次升级都单独计费。sub2api 提交前先查询草稿任务，读取草稿时长。
- 草稿未完成、已失败、不符合条件或已过期时返回 400；草稿未知或属于其他调用方时返回 404。这些错误都不计费。

**结果字段**：

- `task_result.videos[]`（专用入口为 `outputs[]`）每项有 `id`（`<task_id>-<index>`）、`url`、`watermark_url`、`cover_url` 和 `duration`；可升级的草稿另有 `expires_at`（Unix 毫秒）。
- 任务数据在已知时带 `credits_consumed`，还可能带 `warnings[]`：无法静音的提示，或 `Kling produced X of Y requested outputs: <原因>`，表示实际输出少于请求条数。
- 失败原因在 `task_status_msg`（专用入口为 `message`）。
- `/v1/videos` 的 `outputs[]` 每项有 `index`、`id`、`duration`，草稿另有 `expires_at`；`warnings[]` 原样返回。用 `GET /v1/videos/{id}/content?index=N` 下载。

**计费**：

| 入口 | sub2api 的记账方式 |
| --- | --- |
| 传统接口、4.5 专用文生和图生入口 | 提交被接受时记账。价格取 `kling-v4-5-preview` 在请求分辨率下的视频价格，省略分辨率时按 480p；计费秒数为 `duration`（默认 5）× 输出条数 |
| `/v1/videos`、网页视频台 | 同上；创建回执的 `billable_duration_seconds` 就是计费秒数 |
| 草稿升级（所有入口） | 提交被接受时按 1080p、草稿时长和 1 条输出记账 |
| 提交报错，回执为 `accepted` | 按上面的规则立即记账 |
| 提交报错，回执为 `submission_unknown` | 先不记账；提交后 24 小时内，同一 API Key 的查询看到任务成功时记账一次 |

条数按提交时的请求计算。`warnings[]` 显示实际输出较少时，sub2api 不会自动按实际条数调整费用。

以下两种 400 都在预留余额前返回：

- 4.5 请求传 `mode: "pro"`：`invalid_request_error`。去掉 `mode` 或改传 `std`。
- `kling_video_price_required`：分组没有为该模型和分辨率配置视频价格。省略分辨率的 4.5 请求按 480p 查价，草稿升级按 1080p 查价。请管理员配置对应价格。

提交失败时的回执与重试规则见第 8 节。

## 5. 图生视频示例

以下正文均 POST 到：

```text
/kling/v1/videos/image2video
```

可以将某个 JSON 示例保存成 `image-request.json` 后提交：

```bash
REQUEST_KEY="$(python3 -c 'import uuid; print(uuid.uuid4())')"
curl --fail-with-body --silent --show-error \
  --connect-timeout 10 --max-time 180 \
  "$SUB2API_URL/kling/v1/videos/image2video" \
  -H "Authorization: Bearer $SUB2API_API_KEY" \
  -H 'Content-Type: application/json' \
  -H "Idempotency-Key: $REQUEST_KEY" \
  --data-binary @image-request.json
```

示例素材地址必须替换为自己的真实公开素材链接。

### 5.1 首帧图：Flash，3 秒

```json
{
  "model_name": "kling-v4-flash",
  "prompt": "保持首帧人物的外貌与服装，人物轻轻转头，镜头平稳",
  "image": "https://your-cdn.example.com/first.png",
  "duration": 3,
  "mode": "std",
  "resolution": "720p",
  "sound": "off",
  "channel": "auto"
}
```

普通 `image` 对应首帧。需要固定第一帧时使用这种方式；全能参考中的 `image_1` 是参考素材，不能当作固定首帧。

### 5.2 首帧 + 尾帧：4.0

```json
{
  "model_name": "kling-v4",
  "prompt": "从首帧自然过渡到尾帧，保持人物和场景一致",
  "image": "https://your-cdn.example.com/first.png",
  "image_tail": "https://your-cdn.example.com/last.png",
  "duration": 5,
  "mode": "std",
  "resolution": "720p",
  "sound": "off"
}
```

首尾帧示例省略了 `aspect_ratio`，让模型按输入画面及通道规则处理。

### 5.3 全能参考：人物 + 场景

```json
{
  "model_name": "kling-v4-flash",
  "prompt": "使用图片1中的人物和服装，在图片2中的街道缓慢行走，保持人物外貌一致",
  "video_mode": "reference",
  "reference_images": [
    {"name": "image_1", "url": "https://your-cdn.example.com/person.png"},
    {"name": "image_2", "url": "https://your-cdn.example.com/street.png"}
  ],
  "duration": 3,
  "mode": "std",
  "resolution": "720p",
  "aspect_ratio": "16:9",
  "sound": "off",
  "prefer_multi_shots": true,
  "channel": "auto"
}
```

### 5.4 全能参考：图片 + 视频，保留视频原声

```json
{
  "model_name": "kling-v4",
  "prompt": "使用图片1中的人物，参考视频1中的动作与镜头运动",
  "video_mode": "reference",
  "reference_images": [
    {"name": "image_1", "url": "https://your-cdn.example.com/person.png"}
  ],
  "reference_media": [
    {"name": "video_1", "url": "https://your-cdn.example.com/motion.mp4"}
  ],
  "duration": 5,
  "mode": "std",
  "resolution": "720p",
  "aspect_ratio": "16:9",
  "sound": "off",
  "keep_original_sound": true,
  "prefer_multi_shots": true,
  "channel": "auto"
}
```

这里 `sound: off` 关闭的是模型生成音频，`keep_original_sound: true` 保留参考视频原声，两者不冲突。没有视频素材时不要传 `keep_original_sound: true`。

### 素材格式与槽位

| 参考模式 | 素材槽位 |
| --- | --- |
| 首尾帧 / 关键帧 | `input`、`tail_image`、`keyframe_1`、`keyframe_2`… |
| 全能参考图片 | `image_1`、`image_2`… |
| 全能参考视频 | `video_1`、`video_2`… |
| 全能参考音频 | `audio_1`、`audio_2`… |

素材条目统一为 `{"name":"槽位名","url":"素材地址或图片Base64"}`。槽位不能重复；按实际模型支持的数量和类型提供。不要额外附加 `duration` 等媒体条目字段，参考视频时长由服务端核验。

- 图片支持公开 HTTP(S) URL、原始 Base64 或 `data:image/...;base64,...`；当前反代支持 PNG/JPEG/WebP，单张解码后最多 10 MiB。4.5 例外：Base64 WebP 返回 400，多图参考只收 PNG/JPEG，首尾帧短边至少 300 px，首帧宽高比须在 0.4–2.5 之间。
- 图片尺寸、比例、张数由模型能力限制。反代 JSON 请求体上限 60 MiB，sub2api 或前置代理可以配置更小的限制。
- 视频、音频可使用前述上传链接，或提供可直接下载的公开 HTTP(S) URL，不能提供本地文件路径、`blob:`、局域网地址或需登录的页面链接。
- 当前 sub2api 会下载并核验参考视频：单个最多 100 MiB，检测时长需大于 0 且不超过 120 秒；这不是模型保证接受 120 秒参考素材，模型仍可进一步限制。
- 当前核验传输不自动跟随视频链接重定向。尽量提供直接返回视频内容的最终地址。
- 提示词可使用「图片1」「视频1」「音频1」引用对应编号。
- Flash 当前不接收音频参考；其他模型也不能直接照搬 4.0 的素材上限。请求遇到能力限制时调整素材或模型，不要静默删除素材继续提交。

## 6. 状态、查询权限与结果

| `data.task_status` | 处理方式 |
| --- | --- |
| `submitted` | 已接收，继续查询 |
| `processing` | 生成中，继续查询 |
| `succeed` | 成功，读取 `task_result.videos` |
| `failed` | 失败，查看 `task_status_msg`，停止轮询 |
| `submission_unknown` | 提交结果未知。停止自动重提；保留任务 ID，稍后用同一 API Key 再查，查询看到成功时才记账 |

查询必须使用创建任务时的 **同一 API Key**，保留原分组绑定。当前任务归属校验包含用户、API Key、分组及上游账号；同一用户换另一把 Key，也可能查不到原任务。

普通兼容接口通过 `videos[].url` 返回结果。网页视频台使用的 `/api/v1/video-studio/tasks/.../content` 属于另一套登录态接口，不应拼进这套外部 API 流程。

## 7. 计费与通道选择

- 最终费用按 sub2api 的模型价格、分辨率、模式、分组倍率及实际记账规则计算；网页工作台显示的是预估值。
- 普通视频使用输出秒数计算视频费用。带参考视频时，当前计费秒数为：

```text
输出视频秒数 + ceil(所有参考视频实际时长之和)
```

例如输出 5 秒，两个参考视频分别为 2.2 秒和 3.1 秒，则计费时长是 `5 + ceil(5.3) = 11` 秒。不能只按输出 5 秒估算。

- 请求省略分辨率时，sub2api 按反代实际生成的档位查价、预留和记账：`mode: pro` 为 1080p，其他请求取模型目录中该模型文生或图生的默认分辨率，例如 3.0、2.6 为 1080p，4.0 为 720p。4.5 默认 480p，3.0 Turbo、Flash 和动作控制默认 720p，4.0 全能参考默认 1080p。传统接口把这个分辨率写入转发正文的 `resolution`，4.0 专用文生、图生入口写入 `settings.resolution`；请求里已有的分辨率不会改动。
- 多条输出按提交时请求的条数计费。任务实际输出少于请求条数时（`warnings[]` 中的 `Kling produced X of Y requested outputs`），费用不会自动调整。

- 费用在提交被接受时记录，不等视频成功；提交报错但回执的 `submission_state` 为 `accepted` 时同样立即记录。回执为 `submission_unknown` 时先不记账：提交后 24 小时内，同一 API Key 的状态查询看到任务成功时补记一次。后续失败是否退款，以实际账单和管理员处理为准，不能自行假设会自动退费。
- 查询状态本身不创建新视频；除上面的补记外，查询不会新增 Kling 生成用量。查询仍受 Key 状态、权限和额度校验影响。
- `channel: auto` 由后面的反代执行每日积分及网页/CLI 切换策略，调用方无需指定账号。
- `browser` 固定网页通道，`paid` 固定官方 CLI 通道；`paid` 是通道名，不表示账户上存在独立于网页总积分的第二份余额。
- sub2api 向下游结算的费用与 Kling 账号池里的积分是两层账目，不能直接用账号积分差推算下游价格。

## 8. 提交超时、重试和幂等边界

为每个新任务保存一个 `Idempotency-Key`，并将业务编号、请求正文、API Key 标识和任务回执关联保存。不同任务使用不同编号；相同编号不要搭配不同正文。

外部 `/kling/v1` 将这个编号按 API Key 和被选中的上游账号做隔离后，再传给反代。**这不是整个网关链路严格“只生成一次”的保证**：重试时可能选到其他上游账号，编号的上游作用域随之变化，反代会把它当作新任务。草稿升级固定在草稿所在账号执行，不受影响。是否重试按下面的提交回执判断，不要自动反复 POST。

反代报错时，错误正文的 `error.data` 可能带提交回执：

```json
{
  "error": {
    "type": "kling_upstream_error",
    "code": 5000,
    "message": "示例错误信息",
    "data": {
      "submission_id": "example-submission-id",
      "task_id": "example-task-id",
      "submission_state": "accepted"
    }
  }
}
```

| `submission_state` | 含义与处理 |
| --- | --- |
| `accepted` | 任务已创建，Kling 已计费，sub2api 也已记账。保存 `task_id` 并查询，不要重提 |
| `submission_unknown` | 不确定 Kling 是否接单。保存 `task_id` 并查询，不要重提；查询看到成功时才记账 |
| `rejected` | 任务没有发出。HTTP 状态为 429 或 5xx 时，可以用同一 `Idempotency-Key` 和同一正文重试；其他状态先修正请求 |

`/v1/videos` 和网页视频台的回执另带 `id`，即之后查询用的统一任务编号。

| 场景 | 建议处理 |
| --- | --- |
| 已取得任务 ID，查询暂时超时/5xx | 保存 ID，稍后继续 GET 查询，不要重新生成 |
| 提交报错，`error.data` 带回执 | 按上表的 `submission_state` 处理 |
| 提交超时、断线或 5xx，没有回执 | 调用方断开后 sub2api 仍会把这次提交做完，接单后照常记账。不要换编号重提；保存 `Idempotency-Key` 和提交时间，请管理员按编号核对 |
| 明确的 400 参数错误、401 鉴权错误等 | 修正错误；按新业务提交保存新的请求记录 |
| 429 | 尊重 `Retry-After`；GET 可退避重试，POST 先看回执，`rejected` 时可用同一编号重试 |

外部 `/kling/v1` 当前没有网页工作台那套 `/submissions/{key}` 回执恢复入口，也不会把调用方的 `Prefer: respond-async` 请求头转发给反代。不要直接套用反代 8020 端口文档里的快速回执和恢复流程。

创建请求建议留足等待时间。任务生成可以持续数分钟，轮询用独立的 30–45 分钟业务等待上限；达到等待上限不代表上游失败，只需保留 ID 后续继续查。

## 9. Python 轮询示例（只查已有任务）

先使用第 2 节创建任务并保存 ID。下面脚本只发送 GET，不会再次创建视频；需要继续等待时重新运行即可。

保存为 `poll_kling.py`：

```python
import json
import os
import sys
import time
from urllib.error import HTTPError, URLError
from urllib.parse import quote
from urllib.request import Request, urlopen

base = os.environ["SUB2API_URL"].rstrip("/")
api_key = os.environ["SUB2API_API_KEY"]
kind = os.environ.get("KLING_TASK_KIND", "text2video")
if kind not in {"text2video", "image2video"}:
    raise SystemExit("KLING_TASK_KIND 只能是 text2video 或 image2video")
if len(sys.argv) != 2:
    raise SystemExit("用法：python3 poll_kling.py TASK_ID")
task_id = sys.argv[1]
url = f"{base}/kling/v1/videos/{kind}/{quote(task_id, safe='')}"
deadline = time.monotonic() + 45 * 60

while time.monotonic() < deadline:
    request = Request(url, headers={"Authorization": f"Bearer {api_key}"})
    try:
        with urlopen(request, timeout=60) as response:
            body = json.load(response)
    except HTTPError as error:
        detail = error.read().decode("utf-8", errors="replace")
        if error.code == 429 or 500 <= error.code < 600:
            print(f"查询暂不可用 HTTP {error.code}，保留原任务继续等待", flush=True)
            time.sleep(10)
            continue
        raise SystemExit(f"查询失败 HTTP {error.code}: {detail}")
    except (URLError, TimeoutError):
        print("查询网络超时，保留原任务继续等待", flush=True)
        time.sleep(10)
        continue

    if body.get("code") != 0:
        raise SystemExit(f"接口错误：{json.dumps(body, ensure_ascii=False)}")
    data = body.get("data") or {}
    status = data.get("task_status")
    print(f"{task_id}: {status}", flush=True)
    if status == "succeed":
        videos = (data.get("task_result") or {}).get("videos") or []
        if not videos or any(not item.get("url") for item in videos):
            raise SystemExit("任务显示成功但结果地址缺失，请保留任务编号核查")
        with open("task-result.json", "w", encoding="utf-8") as output:
            json.dump(body, output, ensure_ascii=False, indent=2)
        for index, video in enumerate(videos, 1):
            print(f"视频 {index}: {video['url']}")
        break
    if status in {"failed", "submission_unknown"}:
        raise SystemExit(data.get("task_status_msg") or status)
    if status not in {"submitted", "processing"}:
        raise SystemExit(f"未知任务状态 {status!r}，请保留任务编号核查")
    time.sleep(5)
else:
    raise SystemExit("等待超过 45 分钟；任务未被取消，请保留任务编号稍后继续查询")
```

运行：

```bash
# 文生视频
python3 poll_kling.py "$TASK_ID"

# 图生视频 / 全能参考
KLING_TASK_KIND=image2video python3 poll_kling.py '替换成图生视频的task_id'
```

## 10. 常见错误

| 现象 | 优先检查 |
| --- | --- |
| 401 / `Invalid API key` | 是否使用 sub2api 用户 API Key，是否过期/禁用；不要传上游 JWT 或 Access/Secret 拼接串 |
| 403 / 权限错误 | Key 所属分组、用户权限和生图/视频权限开关 |
| 403 / code 1103 | 需要会员账号：4.5 的多条输出和草稿升级都要求反代账号是会员 |
| 404 / 模型不可用 | 路径是否带 `/kling/v1`；分组白名单是否放行模型 |
| 404 / `Video request not found` | 是否使用创建任务的同一 API Key、分组和正确查询接口；任务绑定默认保留 24 小时（480p 的 4.5 任务为 15 天），过期后同样返回 404 |
| 404 / `Draft source task not found` | `draft_id` 是否来自同一 API Key 创建的 4.5 任务，任务绑定是否已过期 |
| 400 / `Unsupported field` | 是否误用了 `model`、`image_url`、`seconds`、`model_mode` 等其他协议字段 |
| 400 / 素材能力错误 | 槽位名称、张数、时长、音频互斥及模型能力是否匹配 |
| 400 / `invalid_reference_video` | 视频地址能否直接下载、是否重定向、大小和媒体元数据是否有效 |
| 400 / `kling_video_price_required` | 分组没有为该模型和分辨率配置视频价格；省略分辨率的 4.5 请求按 480p 查价，草稿升级按 1080p 查价 |
| 400 / 4.5 不支持的 `mode` | 4.5 没有 std/pro；去掉 `mode` 或改传 `std` |
| 402 / 余额或额度不足 | sub2api 用户余额、Key 配额、订阅或上游账号积分 |
| 429 | 并发、速率限制或当前账号容量 |
| 502 / 上游错误 | 查看 `error.message` 和 `error.data` 回执；有 `task_id` 时按任务查询，没有回执时按第 8 节处理 |
| 一直 `processing` | 保留任务 ID，查看原任务状态；不要重复 POST 生成 |
| 图生人物或首帧不符合预期 | 需要固定首帧时使用 `image`；全能参考只提供人物/场景参考，不保证逐像素一致 |

成功响应通常是 Kling 的 `code/message/data` 格式，网关错误通常是 `{"error":{"type":"...","message":"..."}}`；反代返回的错误另带 `error.code`（Kling 错误码）和 `error.data`（提交回执，见第 8 节）。客户端应同时检查 HTTP 状态和 JSON 正文。

## 11. 外部接口与网页视频台的区别

| 项目 | 本文外部接口 | 网页视频台内部接口 |
| --- | --- | --- |
| 路径 | `/kling/v1/...` | `/api/v1/video-studio/...` |
| 鉴权 | sub2api 用户 API Key | 网站登录 JWT |
| 模型字段 | `model_name` | `model`，网页会进一步映射 |
| 分组 | API Key 绑定的 Kling 分组 | 网页按 `X-Video-Studio-Group` 选择可用视频分组 |
| 返回编号 | 传统格式 `data.task_id` | 标准化的 `id`，部分带 `klingmotion:` / `klingi2v:` / `kling4:` / `klingdraft:` 前缀 |
| 提交恢复 | 参见第 8 节，不能假设有网页恢复能力 | 网页有独立持久化回执及原任务恢复机制 |

第三方系统对接使用本文的外部接口。不要从网页开发者工具复制登录态接口后，只把登录 JWT 换成用户 API Key。

## 12. 当前部署的功能边界

- 不提供 OpenAI Chat Completions 风格的视频生成功能。
- 4.0 可选 `4k`，`1080p` 或 `4k` 可选 `"hdr":"hdr"`（原生格式使用 `settings.dynamic_range`）。请按实际模型权限和分组价格选择。
- 支持批量输出的视频模型可在传统接口传 `video_count`，专用视频接口传 `settings.n`；接受 1–4 的整数。按输出条数乘每条计费秒数结算，控制条数以模型及通道声明为准。动作控制单次输出一条。
- 当前反代不支持 `callback_url`，4.5 专用入口传非空的 `options.callback_url` 返回 400。`external_task_id` 只有 4.5 专用入口的 `options` 接受。查询都使用任务编号轮询。
- 图片文件不使用 `multipart/form-data` 直接上传到这些视频端点；用公开图片 URL 或图片 Base64。
- 视频参考会影响计费时长，模型支持的素材组合还受上游实时能力限制。
- 4.0 和 4.5 专用入口使用 `/tasks` 查询和 `data[].outputs`；普通 `/videos/...` 接口使用对应的分类查询及 `data.task_result`。4.0 的两种接口都能提交各自格式的全能参考任务。

请求中的示例素材 URL 请换为业务方自己的公开素材。

## Dreamina 模型目录与生成

使用启用了媒体生成的 Kling 分组 API Key。查询 `GET /dreamina/v1/models?type=image` 或 `?type=video` 获取当前账号的模型 ID、模式和各模式的提示词上限（最多 100000 个字符）。Kling 4.5 Preview 和 3.0 Turbo 使用 `/kling/v1/videos/text2video` 或 `/kling/v1/videos/image2video`，`model_name` 分别为 `kling-v4-5-preview` 和 `kling-v3-turbo`；4.5 的其他入口见第 4 节「Kling 4.5 Preview」。

Dreamina 生成先发起报价，再确认积分上限：

1. `POST /dreamina/v1/images` 或 `/dreamina/v1/videos`，带唯一 `Idempotency-Key`。图片传 `model`、`content: [{"type":"text","text":"…"}]`、`ratio`、`resolution`，可选 `quality`。视频另传 `duration`。按模型目录提供 `mode` 和 `references`，图生图同样使用 `references`；`count` 可请求多条输出，上限以模型目录为准，最多 16 条。
2. `POST /dreamina/v1/{images|videos}/{id}/approve`，正文为 `{"approved_credit_ceiling": 报价积分上限}`。确认扣费需要分组已设置相应价格。
3. `GET /dreamina/v1/{images|videos}/{id}` 查询状态，成功后在同一路径追加 `/content` 下载，`?index=N` 选择第 N 条输出（从 0 开始，最大 15）。参考素材通过 `POST /dreamina/v1/assets` 上传。

- 参考素材和任务按 API Key 隔离：其他 Key 上传的参考素材不能使用（400），其他 Key 的任务返回 404 `DREAMINA_TASK_NOT_FOUND`。更新前上传的参考素材和创建的任务没有记录 API Key，同一用户在同一分组内仍可继续使用，无需重新上传或重新创建。每个调用方的参考素材有配额，超出时返回 429 `DREAMINA_REFERENCE_QUOTA` 或 `DREAMINA_REFERENCE_STORAGE_FULL`。
- 报价覆盖所有请求的输出，sub2api 按实际交付的条数结算。
- 参数错误返回 400。反代判定的错误原样返回，`error.field` 指出出错的字段。
- `/content` 支持单个 `Range` 请求，返回 206；范围无效时返回 416 并带 `Content-Range`。响应带 `Accept-Ranges`。首个字节最多可能要等 15 分钟，客户端超时应留足时间。
