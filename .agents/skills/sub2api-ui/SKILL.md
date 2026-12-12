---
name: sub2api-ui
description: Sub2API 前端界面规范与验收流程。Use for any change, review or polish of user-facing pages and components in this repo's frontend (Vue 3, Tailwind, vue-i18n), including layout, color, copy, Chinese and English text, dark and light mode, mobile, accessibility, navigation and empty states, and whenever the user asks to 改界面、优化页面、调样式、改文案 or check the design. Holds the established client look, the copy rules the user set, and the checks to run before handing work back or deploying.
---

# Sub2API 界面规范

这里记录的是已经上线、用户认可过的做法。通用设计技能（impeccable、baseline-ui、fixing-accessibility、fixing-motion-performance、web-design-guidelines）和本文件冲突时，在本仓库以本文件为准，冲突点见文末。

用户不会自己提设计需求（自称纯小白），所以改完要自己截图检查，不要等用户指出问题。

## 先认清改的是哪一块

| 区域 | 外壳 | 说明 |
|---|---|---|
| 用户端页面 | `frontend/src/components/layout/CyberClientShell.vue`（`AppLayout.vue` 对非 `/admin` 路由使用它） | 本规范主要针对这里 |
| 登录、注册等 | `AuthLayout.vue` | 同样带 `client-shell` 类 |
| 创作中心 `/studio` | `InfiniteCanvasView.vue` 加 `components/canvas/studio-shell.css`、`studio-night.css` | 有自己的主题变量，改之前先读这两个 CSS |
| 管理后台 `/admin/*` | `AppLayout.vue` 里的旧侧边栏 | 用户没要求时，不要把用户端的样式搬过去 |

侧栏、手机底栏和 ⌘K 面板的入口都来自 `src/composables/useClientNav.ts`。加入口改这里，不要在外壳或面板里另写一份。

## 文案（用户明确提过的要求）

- 中文界面只写中文。英文只留给产品名、模型名和通用技术词（API、Token、RPM、cURL、Claude Code 等）。不加装饰性英文标签（如 `NEURAL CREDIT VAULT`），也不写中英混排的标题（如 `算力网关 Console`）。
- 页面名用直白的叫法：仪表盘、创作中心、模型广场、API 密钥、使用记录、钱包、个人资料、管理后台（`cyberOs.rail.*`）。不起"指挥舱""星图""金库"这类主题名。
- 模板里不写死任何用户能看到的文字，包括 `aria-label`、`title`、`placeholder` 和提示消息。`src/i18n/locales/zh/` 和 `en/` 两套文件必须同时加同名 key。
- 每个路由在 `src/router/index.ts` 里配 `titleKey`，浏览器标签页标题也要是中文。
- 后端默认副标题是英文 `Subscription to API Conversion Platform`。显示站点副标题时用 `resolveSiteSubtitle()`（`src/utils/siteSubtitle.ts`）换成中文兜底。
- 不编造数字。SLA、可用率、延迟、用户数这类数据只能来自接口，拿不到就不显示这一块。

## 外观

- 默认外观跟随系统：`main.ts` 在没有保存过主题时跟随系统 `prefers-color-scheme`，用户手动切换后持久化到 `localStorage.theme`。Tailwind 用 `darkMode: 'class'`，写颜色时同时写 `dark:` 版本，两种模式都要看。
- 色板在 `frontend/tailwind.config.js`：`primary` 是青色（500 = `#06b6d4`），`accent` 是紫色，`dark` 是自定义深色阶（暗色页面底色 `dark-950`）。浅色页面底色 `#f3f7fc`。不新增色板。
- 字体用 Tailwind 配置里的系统字体栈，不引入网络字体。
- 外壳：桌面端是左侧 68px 宽的悬浮图标栏（`lg` 以上显示），手机端是底部悬浮导航栏。外壳的底部留白已经算上 `env(safe-area-inset-bottom)`，新加的固定定位元素也要算。
- 背景只有 `bg-mesh-gradient` 加 `.cyber-grid-pattern`（32px 细网格，透明度很低）。不再加光斑、动态背景或大面积发光。
- 卡片用 `.cyber-hud-card`，页面顶部的大块用 `.cyber-hero`，都定义在 `src/style.css`。不另造卡片样式。
- 页头紧凑、不加外框：一行 `h1`（`text-xl font-extrabold tracking-tight text-slate-900 dark:text-white sm:text-2xl`），可选一个统计小胶囊，下面一行 `text-xs` 说明。每页一个 `h1`，区块标题用 `h2`。参考 `KeysView.vue`、`CreditVaultView.vue`、`ModelPlazaContent.vue`。
- 按钮用 `src/style.css` 里的 `.btn` 系列。渐变的 `.btn-primary` 只给当前区域最主要的动作：页头、每张卡片、每个弹窗各最多一个，其他动作用 `.btn-secondary` 或 `.btn-ghost`。删除这类危险操作用 `.btn-danger`，并先用 `ConfirmDialog` 确认。
- 分段切换和标签页用 `.tab-active` / `.tab-inactive`，加 `aria-pressed`，高度至少 34px。
- 用户端外壳里的表格页用 `TablePageLayout` 并加 `auto-height`（见 `KeysView.vue`、`AvailableChannelsView.vue`），不做固定高度的内层滚动。
- 数字、金额、用量加 `tabular-nums`。

## 交互模式

- 空状态用 `EmptyState`，给一个明确的下一步（`actionText` 加 `actionTo`）。筛选后为空时给"清除筛选"按钮。
- 弹窗用 `BaseDialog`，确认用 `ConfirmDialog`。自己写的抽屉要有 `role="dialog"`、`aria-modal="true"`，并调用 `useStudioDialog(ref, close, openRef)`，它负责初始焦点、Tab 循环、Esc 关闭和关闭后归还焦点。
- 复制用 `useClipboard().copyToClipboard`，它自带成功和失败提示。页面上只显示打码的密钥，复制时给完整值；没有真实值时禁用复制按钮，不复制占位文本。
- 能直接带用户去做事，就不要只链接到页面：`/keys?create=1` 直接打开创建密钥弹窗，`/vault?tab=recharge` 直接到充值。新功能沿用这种 query 参数；打开弹窗这类一次性参数处理完用 `history.replaceState` 去掉，参考 `KeysView.vue`。
- 新用户引导是仪表盘上的"三步开始使用"卡片（`cyberOs.start.*`）：创建密钥、复制接入配置、发起第一次调用。用户有了密钥并且产生过调用后隐藏。
- 功能开关：入口和按钮都跟着 `isFeatureFlagEnabled(FeatureFlags.xxx)`（`src/utils/featureFlags.ts`）走，例如支付关闭时不显示充值按钮。简易模式（`authStore.isSimpleMode`）下导航只保留仪表盘、模型广场和 API 密钥。

## 可读性和无障碍底线

- 文字对比度：正文至少 4.5:1，24px 以上或 18.66px 以上的粗体至少 3:1，浅色和暗色都要达到。
- `src/styles/readability.css` 在 `.client-shell` 范围内把偏浅的文字颜色调深：浅色模式里 slate-300/400 调成 slate-500，slate-500 调成 slate-600，各彩色的 500/600 调成 700；暗色模式里 `dark:text-*-500/600` 调亮。不在外壳里的新布局要加 `client-shell` 类并引入这个文件，`AuthLayout.vue` 和 `NotFoundView.vue` 就是这样做的。写新代码时直接选够深的颜色，不靠这个文件兜底，也不用 `!important` 去对抗它。
- 点击区域：桌面端至少 24×24px，触屏至少 32×32px，主要按钮在手机上最好 36 到 44px。
- 每个控件都要有名字：有可见文字就够了；只有图标的按钮加来自 i18n 的 `aria-label`。纯装饰的图标和 logo 用 `alt=""` 或 `aria-hidden="true"`。切换按钮加 `aria-pressed`，展开菜单加 `aria-expanded`，当前导航项加 `aria-current="page"`。
- 不去掉焦点框。`.client-shell` 已经给链接、按钮等加了 2px 青色 `focus-visible` 描边，`.btn` 有自己的焦点环。
- 动画只动 `transform` 和 `opacity`，交互反馈不超过 200ms，不加新的循环动画。系统开启"减少动态效果"时，`readability.css` 会把外壳内的动画压到 1ms。
- 手机宽度 390px 下不能出现横向滚动。新写的整屏高度用 `dvh`。

## 交付前的检查

在 `frontend/` 目录执行。这台机器的 Node 内存上限是 2 GB，测试要串行跑。

1. 相关单元测试：`pnpm exec vitest run --maxWorkers=1 --minWorkers=1 <spec 文件>`。改了文案还要跑 `src/i18n/__tests__/` 下的 `localeKeyCompleteness.spec.ts`、`localesNoKeyCollision.spec.ts` 和 `localesMessageCompile.spec.ts`。
2. 类型检查：完整的 `vue-tsc -b` 在 2 GB 下会内存溢出。临时建 `node_modules/.claude-tsc/tsconfig.json`，写 `"extends": "../../tsconfig.json"`，`include` 填 `../../src/**/*.d.ts` 加上改过的文件，然后运行 `NODE_OPTIONS=--max-old-space-size=2048 pnpm exec vue-tsc --noEmit -p node_modules/.claude-tsc/tsconfig.json --pretty false`，跑完删掉这个临时目录。汇报时说明没有跑完整检查。
3. 代码风格：`pnpm exec eslint <改过的文件>`。
4. 打包：`pnpm run build:bundle:low-memory`，产物在 `../backend/internal/web/dist`。
5. 截图巡检，脚本在本技能的 `scripts/` 目录（仓库根目录下的 `.agents/skills/sub2api-ui/scripts/`）。`mock-api.js` 在浏览器里伪造登录和接口数据，不需要也不允许用用户的真实账号。
   - 后台启动预览：`pnpm exec vite preview --outDir ../backend/internal/web/dist --port 4174 --strictPort --host 127.0.0.1`，它把 `/api` 转给 :8080。只想看已部署的版本时，可以直接用 `http://127.0.0.1:8080`。
   - 运行：`PLAYWRIGHT_CORE_FROM=/home/t3code/projects/kling-multi node ../.agents/skills/sub2api-ui/scripts/audit.mjs /home/t3code/.t3/tools/chrome-headless-shell/linux64/<版本>/chrome-headless-shell http://127.0.0.1:4174 /tmp/sub2api-ui-audit/<本次名称> [页面过滤词]`。`playwright-core` 不在前端依赖里，`PLAYWRIGHT_CORE_FROM` 指向一个装了它的目录。
   - 全量是 15 个页面乘 4 种视图（桌面、手机各分浅色、暗色），约 3.5 分钟。每个页面视图输出一行计数（contrast、small、unnamed、overflow、errors），截图和 `results.json` 写进输出目录。只看一个页面时加过滤词，例如 `keys`。新增页面时把它加进 `audit.mjs` 的 `PAGES`，需要的假数据加进 `mock-api.js`。
   - 2026-12-01 的基线：对比度不足 56 处（主题色块和品牌色徽章，判定可以接受），无名称控件 0，控制台报错 0。改动不能让这些数字变差。
6. 自己看截图：至少看改动页面在桌面和手机、浅色和暗色下的样子，确认没问题再交付。
7. 只在用户要求时部署，部署用 `server-deploy` 技能。

不要丢弃、重置或覆盖工作区里别人未提交的改动。只在用户要求时提交或推送。

## 配合通用设计技能

- 整体挑问题、精修、降噪：`impeccable`（critique、audit、polish、quieter、clarify、typeset、layout）。
- 快速清理间距和层级：`baseline-ui`。
- 新加表单、弹窗、键盘操作：`fixing-accessibility`。
- 动画卡顿：`fixing-motion-performance`。
- 改完收尾体检：`web-design-guidelines`。

已知冲突，以本文件为准：

- `baseline-ui` 面向 React：它要求的 `motion/react`、`cn`（clsx 加 tailwind-merge）、Base UI、Radix 都不适用。本项目是 Vue 3，不要为了它引入这些库。
- `baseline-ui` 禁止渐变、紫色渐变和发光。本项目定型的主按钮渐变和导航选中项的微光保留，除此之外不加新的渐变和发光。它还禁止改字间距，现有标题的 `tracking-tight` 保持不动。
- `impeccable` 会想在仓库里创建 `PRODUCT.md`、`DESIGN.md` 和 `.impeccable/`。先问用户，不擅自提交。用户没说要重新设计时，只做上面列的精修类命令，不走"新视觉方向"的流程。
