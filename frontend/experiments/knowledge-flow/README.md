# 知识流转背景：真实布局离线预览

仅用于测试视觉评审，不是生产系统或真实业务数据。按用户要求监听 `0.0.0.0:5174`，允许局域网访问；无后端代理、正式登录、模型调用或正式数据写入。

从 `frontend` 目录运行：

```powershell
npx vite --config experiments/knowledge-flow/vite.config.ts
```

打开 http://127.0.0.1:5174/?preview=knowledge-flow 。

同网段其他主机可打开 http://192.168.10.131:5174/?preview=knowledge-flow （当前以太网 IP；本机 IP 变化后需更新地址）。当前 Windows 私有网络已有 Node.js 入站允许规则，未关闭防火墙或更改正式服务。

## 与真实系统的对齐依据

依据当前仓库源码，而非独立设计一套后台样式。直接读取真实组件，不修改它们。

| 区域 | 复用 / 依据 |
| --- | --- |
| 系统主题、颜色与平台适配 | `src/assets/theme/theme.css`、`src/views/platform/wenyuan-platform.less` |
| 工作台布局与断点 | `src/views/workbench/WorkbenchPage.vue` 的结构及原始 `workbench.less` |
| 工作台横幅与动画 | 新设计使用预览内 `DesignHero.vue`；原样对比使用原始 `WorkbenchHero.vue`、`WorkbenchHeroCanvas.vue` |
| 统计、知识库、智能体、动态、提示卡 | 原始 `WorkbenchStats`、`WorkbenchKnowledgeSection`、`WorkbenchAgentSection`、`WorkbenchActivity`、`WorkbenchTip` |
| 文字、控件与图标 | 原系统 vue-i18n 文案、TDesign、离线图标精灵、侧栏 SVG 资源、AgentAvatar |
| 侧栏 | 按 `menu.vue`、`WorkspaceSwitcher.vue`、`SidebarStorageUsage.vue`、`UserMenu.vue` 复刻结构，保留五项导航、折叠/展开、搜索、最近对话、存储与账号区 |
| 知识库列表 | 按 `KnowledgeBaseList.vue` 及平台适配层复刻标题、创建按钮、范围筛选、分组、卡片、收藏、计数和创建者；列数沿用内容宽度 600 / 940 / 1320 / 1720 的 2 / 3 / 4 / 5 列断点 |
| 新对话 | 按 `creatChat.vue`、`Input-field.vue` 复刻品牌标记、标题、四张推荐卡与工具栏；直接复用 `suggested-questions.less` |
| 智能体、共享空间与文档 | 按对应页面的布局、卡片和工具栏复刻，提供本地示例切换 |

工作台统计、知识卡片、智能体和动态继续使用原始组件，新设计只在预览中替换横幅并调整表层。其他有账号、权限或接口依赖的页面采用结构复刻与离线交互。这里不声称与某个已部署实例的账号数据、权限菜单或配置完全相同。演示角色为非 Lite 版本的空间所有者。

## 2026-11-02 新设计稿

新稿「轻透知识空间」见同目录 DESIGN-DRAFT.md。雾白与冷灰构成中性底色，翡翠绿保留操作强调，少量雾蓝及原有统计语义色提供层次。DesignHero.vue 是仅用于本次评审的新主横幅；原有工作台统计、知识卡片、动态组件继续复用，redesign.less 在预览根节点内调整其表层、字体与边界。

主横幅采用约 216px 的紧凑桌面布局，以层叠向量平面替代文档和回答卡框；窄窗口隐藏辅助插画，避免上下堆叠撑高。全屏背景改为连续曲面、等距网格和检索点阵，移除气泡、文档轮廓及仿文本装饰。半透明用于侧栏、顶栏、统计和辅助区域，正文卡片更实、输入区最实。

底部「对比原始样式」恢复原始 WorkbenchHero 和源码表层；「暂停背景」同时暂停新增 Canvas 背景与新横幅动画。支持后台暂停、系统减少动态效果及卸载清理。默认背景强度 70%。

## 隔离和验证

- 独立 Vite 根目录、端口和内存路由。正式 `main.ts`、认证路由与应用初始化不参与预览。
- 真实显示组件的跳转由内存路由承接。数据取自 `fixtures.ts`；收藏、筛选、示例文档、搜索与提问反馈均为本地演示。
- 没有生产 API 代理。上传、创建等业务动作只展示离线提示；不会连接真实服务。
- 使用原有显示组件时产生的本地偏好仅属于测试服务的独立 origin，不修改正式站点的账号或设置。
- 正式入口没有导入此目录；不执行正式构建、Docker 发布、生产服务重启或远程部署。

```powershell
npx vue-tsc --noEmit -p experiments/knowledge-flow/tsconfig.json
npx vite build --config experiments/knowledge-flow/vite.config.ts
```

独立产物位于 `frontend/node_modules/.cache/knowledge-flow-preview`，不覆盖正式 `dist`。

用户已确认该样式，前端源码已接入相同画布（固定 70%）和紧凑横幅；本预览仍是独立离线入口，未部署正式服务。
