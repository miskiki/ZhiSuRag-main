# 正式环境部署与报告导出

`zhishu` Compose 项目运行后端、前端、文档解析、PostgreSQL 和 Redis。报告任务与 Word/PDF 导出在后端进程内运行。模型服务由部署方另行配置。

## 从发布标签构建

1. 检出发布标签，将 `.env.example` 复制为 `.env`，配置数据库和文件存储。将 `ZHISHU_VERSION` 设为发布标签，并将 `ZHISHU_COMMIT_ID` 设为 `git rev-parse HEAD` 的结果。
2. 在仓库根目录执行 `bash scripts/build_frontend_dist.sh`。Compose 默认启用企业组织功能。如需关闭，在 `.env` 中设置 `ZHISHU_ENTERPRISE_ENABLED=false`，并用 `VITE_ENTERPRISE_ENABLED=false bash scripts/build_frontend_dist.sh` 构建独立的前端静态包。
3. 执行 `docker compose -p zhishu build app frontend`。先执行 `docker compose -p zhishu up -d --wait postgres redis docreader app`，待后端健康后执行 `docker compose -p zhishu up -d --no-deps --wait frontend`。更新或回滚时也按此顺序启动，避免 Nginx 在后端服务地址可解析之前启动。
4. 使用本机覆盖配置的 Windows 部署，可用 `start_zhishu.bat` 和 `stop_zhishu.bat` 管理这五个服务。脚本读取本机的 `docker-compose.override.yml`；如无额外覆盖，可创建内容为 `services: {}` 的文件。两条脚本均支持 `--check` 预演。

Windows 发布若将前端文件挂载到 Nginx，请把 `website-docs` 的 `npm run build` 输出（`.vitepress/dist`）复制到同一个前端发布目录的 `docs/` 下，并使用仓库的 `frontend/nginx.conf` 模板。切换后核对 `/docs/`、一个无 `.html` 后缀的文档链接和 `/docs/favicon.svg`，再验证不存在的文档路径返回 404。

## 连接本机或局域网模型

在「模型配置」中，可直接填写 `127.0.0.1:8081` 或 `192.168.1.5:8081`。通用和 OpenAI 提供商的简写默认补上 `http://` 和 `/v1`。有自定义路径或 HTTPS 时请填写完整 URL。Compose 会在测试连接和保存时把回环地址转换为宿主机网关。模型服务须监听容器可达的地址。

如目标受私网访问限制，在部署时按需将 `host.docker.internal` 或指定的局域网 IP 加入现有 SSRF 白名单。同一部署中的模型复用该配置。

## 启用报告任务

在本机配置中启用 `report.enable`，并填写从后端容器可访问的 `report.llm_base_url` 和报告模型服务要求的 `report.llm_model`。也可在本机环境中提供 `REPORT_LLM_ENDPOINT` 和 `REPORT_LLM_MODEL`，并让相应 YAML 项留空。模型标识与实际连接地址属于部署配置。

Compose 将三套 Word 母版以只读方式挂载到后端，报告任务写入 `report-tasks` 数据卷。PDF 使用容器内的 LibreOffice 从同一份 Word 转出。部署方可将已获授权的中文字体以只读方式挂载到 `/fonts`；字体缺失时使用容器提供的中文字体回退，页数和换行可能随字体而变化。

版本升级前保留上一版镜像和本机覆盖配置，并备份数据库。停止脚本保留容器和数据卷。
