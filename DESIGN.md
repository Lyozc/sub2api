---
name: Sub2API 用户端
description: 遵循 Apple Human Interface Guidelines 双层材质与语义分组层级的创作者工作台
colors:
  light-paper: "#f5f5f7"
  light-panel: "#ffffff"
  light-elevated: "#efeff4"
  light-ink: "#1d1d1f"
  light-muted: "#56565c"
  light-line: "#e2e2e8"
  light-accent: "#6d28d9"
  light-signal: "#0284c7"
  dark-paper: "#10111a"
  dark-rail: "#141622"
  dark-panel: "#181a28"
  dark-elevated: "#212437"
  dark-ink: "#f0f1fa"
  dark-muted: "#a3a9c8"
  dark-line: "#292d44"
  dark-accent: "#9ba8ff"
  dark-cta: "#575be6"
  dark-signal: "#38bdf8"
rounded:
  segment: 7px
  control: 10px
  panel: 14px
spacing:
  small: 8px
  standard: 16px
  panel: 20px
---

## Overview

创作中心就是首页：普通用户打开站点或登录后直接进入 `/studio`，顶栏正中是「对话 · 生图 · 视频」三段式创作模式切换，左右方向键也能切换，各模式的草稿和结果互不打断。批量工坊、词库、作品、配置收在右侧单色工具区。简易模式隐藏创作中心，首页仍是仪表盘；管理员仍进管理后台。

仪表盘退居为账户概览：创作入口与黑曜石余额通行卡并列，近期调用、用量和开发者接入放在下方。钱包把金额、兑换和充值放在一个视线范围内。

## Materials & Layers (Apple HIG)

严格区分内容层与功能层：
- **内容层**（页面画布、卡片、表格、代码块）使用不透明语义分组底色（`--client-paper` / `--client-panel` / `--client-elevated`），绝不叠加玻璃模糊。
- **功能层**（顶部通栏、手机底部悬浮标签栏、个人菜单、⌘K 搜索面板、详情抽屉）采用 Regular Liquid Glass（`backdrop-filter: blur(24px) saturate(1.45)`），并在系统开启「降低透明度」或「增强对比度」时自动退回不透明实底。
- 首页与登录页的多媒体画幅采用底部平滑暗角渐隐替代硬切色块，让影像完整延伸至边缘。

## Colors

浅色界面使用 `#f5f5f7` 分组冷灰画布与纯白卡片，深色界面使用「午夜靛蓝」五级层级（`#10111a` 画布、`#141622` 侧栏与顶栏、`#181a28` 卡片、`#212437` 抬升区、`#2e324d` 激活滑块）配合 `#575be6` 主操作按钮与 `#9ba8ff` 星夜高亮文字，正文与次级文字均满足 WCAG AA（≥ 6.6:1）。导航与工具栏默认保持单色克制，仅当前激活项和主操作按钮使用强调色；图表以紫罗兰/星夜靛蓝实线表示总 Token，以天青色虚线表示缓存命中。[client-proof.css](frontend/src/styles/client-proof.css)

## Typography

沿用系统字体栈（SF Pro / PingFang SC 等），不压缩字重、不对中文导航使用斜体，最小辅助字号保持在 11px 以上。金额和用量使用 `tabular-nums` 等宽数字，代码用等宽字体。中文和英文分别写入各自的语言文件。

## Layout & Components

桌面端左侧为侧边图标栏（创作中心排在第一位），手机端为底部悬浮 Liquid Glass 标签栏，右上角胶囊在窄屏直接展示可用余额；顶栏不再重复对话 / 生图 / 视频快捷入口。创作模式切换为外轨 `14px` = 滑块 `10px` + `4px` 内边距，其余分段切换统一使用同心圆角（外轨 `10px` = 内滑块 `7px` + `3px` 内边距）与抬升滑块。所有按钮具备明确的按压反馈与键盘焦点框，并遵守系统的「减少动态效果」设置。
