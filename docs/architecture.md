# Luix DB Admin 架构设计

> **状态**：第一期的功能（骨架、浏览、编辑与 SQL、导出）已完成，等待发布首个版本
> **最后更新**：2026-12-25
> **定位**：开源、自托管的网页数据库管理工具，支持 PostgreSQL、MySQL、SQLite，用来替代 Adminer

## 1. 目标与范围

一个容器即可运行，登录后在浏览器里查看和修改数据库。

设计原则：

1. **部署简单**：单个 Go 程序，自身数据存 SQLite，不依赖其他服务。
2. **默认安全**：能登录就能操作数据库，因此缺少关键配置时拒绝启动，不提供默认密码。
3. **数据不失真**：看到的值就是数据库里的值，大整数、小数、二进制都不能在传输或显示时改变。
4. **不隐藏 SQL**：界面上的每个修改，执行前都能看到对应的 SQL。

### 1.1 分期

| 功能 | 第一期 | 第二期 | 按需 |
| :--- | :---: | :---: | :---: |
| Standalone / OIDC 登录 | ✓ | | |
| 连接管理（界面添加、环境变量预置、只读开关） | ✓ | | |
| 浏览库、schema、表、视图，查看列、索引、外键、建表语句 | ✓ | | |
| 数据浏览：筛选、排序、分页 | ✓ | | |
| 行内新增、修改、删除 | ✓ | | |
| SQL 编辑器：补全、多语句、取消、历史、收藏 | ✓ | | |
| 新建数据库 | ✓ | | |
| 导出 CSV / SQL | ✓ | | |
| 建表、改表、索引、外键、视图 | | ✓ | |
| 导入 CSV / SQL | | ✓ | |
| 执行计划 | | ✓ | |
| 数据库用户与权限、进程列表 | | | ✓ |
| 多用户、按连接授权、审计页面 | | | ✓ |
| SSH 隧道、ER 图、MariaDB | | | ✓ |

### 1.2 不做

- **整库备份与恢复**：用 `pg_dump`、`mysqldump` 等专用工具。本项目的 SQL 导出只用于搬运少量数据，不保证能完整还原数据库。
- **跨请求保持的手动事务**：浏览器关闭会留下未提交的事务和锁，见 6.3。

### 1.3 支持的版本

| 数据库 | CI 测试 | 说明 |
| :--- | :--- | :--- |
| PostgreSQL | 15、18 | 之间的版本预期可用 |
| MySQL | 8.0、8.4 | MariaDB 第一期不承诺支持 |
| SQLite | 随驱动内置的版本 | 不支持 SQLCipher 等加密文件 |

---

## 2. 技术栈

| 层级 | 选型 | 说明 |
| :--- | :--- | :--- |
| 后端 | Go 1.27、chi | `CGO_ENABLED=0`，单个静态二进制 |
| 公共能力 | `luix-go` | OIDC、账号、会话、加密、ID、静态文件 |
| 自身存储 | SQLite（`modernc.org/sqlite`）、goose、sqlc | 与 luix-video、luix-read 相同 |
| 目标库驱动 | `pgx/v5`、`go-sql-driver/mysql`、`modernc.org/sqlite` | 均为纯 Go |
| 前端 | React 19、TypeScript、Vite、Tailwind CSS v4、`@luixtech/ui` | TanStack Query 获取数据 |
| SQL 编辑器 | CodeMirror 6 + `@codemirror/lang-sql` | 自带三种方言，体积比 Monaco 小 |
| 数据表格 | TanStack Virtual | 只渲染可见行；排序和筛选都在数据库完成，所以不需要 TanStack Table |
| 部署 | Alpine 镜像、GitHub Actions、GHCR | amd64 |

界面与 README 使用英文，代码注释使用英文。端口：服务 `3040`，前端开发服务器 `3045`。

---

## 3. 总体架构

```mermaid
flowchart TB
  User(("浏览器")) -->|"本地管理员或 OIDC"| Web

  subgraph app["luix-db-admin（单容器 :3040）"]
    Web["React 控制台"] --> API["HTTP API<br/>internal/api"]
    API --> Guard["会话、管理员与来源校验"]
    Guard --> Service["业务层<br/>internal/service"]
    Service --> Store[("自身数据 SQLite<br/>/data/luix-db-admin.db")]
    Service --> Pool["连接池管理<br/>internal/pool"]
    Pool --> Driver["统一接口 internal/engine"]
    Driver --> PG["postgres"]
    Driver --> MY["mysql"]
    Driver --> SL["sqlite"]
  end

  PG --> PGDB[("PostgreSQL")]
  MY --> MYDB[("MySQL")]
  SL --> File[("挂载的 .db 文件")]
```

### 3.1 目录结构

```text
luix-db-admin/
├── cmd/dbadmin/            # 启动与组装
├── db/{migrations,queries} # 自身数据的表结构与查询
├── internal/
│   ├── api/                # 路由与接口
│   ├── service/            # 连接、浏览、行编辑、SQL 执行、导出
│   ├── engine/             # 统一接口与公共类型
│   │   ├── postgres/
│   │   ├── mysql/
│   │   └── sqlite/
│   ├── pool/               # 目标库连接池
│   ├── sqlsplit/           # 按方言拆分多条语句
│   ├── config/             # 环境变量
│   └── db/                 # sqlc 生成代码
├── frontend/
├── docs/
├── Dockerfile
├── docker-compose.yml             # 共享 PostgreSQL + OIDC
├── docker-compose.standalone.yml  # 单独运行
├── LICENSE
└── README.md
```

---

## 4. 登录

| | Standalone | OIDC（默认） |
| :--- | :--- | :--- |
| `AUTH_MODE` | `local` | `oidc` |
| 谁能登录 | `ADMIN_USERNAME` / `ADMIN_PASSWORD` 配置的一个账号 | 身份服务里有 `luix-db-admin:admin` 角色的账号；设置了 `ADMIN_EMAILS` 时，改为白名单里且邮箱已验证的账号 |
| 缺少配置 | 没有 `ADMIN_PASSWORD` 拒绝启动 | 没有 OIDC 参数拒绝启动；没有角色也没有白名单时谁都不能登录 |
| 权限 | 管理员 | 管理员 |

- **角色**（默认）：使用 luix-go 的 `account.AdmitRoles`，自动请求 `roles` scope，读取 `roles` 声明。取消角色后，已有会话最长还能用到会话到期（7 天，或 24 小时无操作）。
- **白名单**（可选，给没有角色功能的身份服务）：使用 luix-go 的 `account.AdmitEmails`。配置后“首个登录者成为管理员”自动失效，并且每次请求都会重新检查，移除邮箱并重启即可收回权限。
- **切换模式**：local 模式也要设置准入规则，只接受 `local:<ADMIN_USERNAME>`。否则从 OIDC 切到 local 后，旧的 OIDC 会话仍然有效。
- **修改密码**：会话里保存登录凭据的 HMAC 指纹，与当前配置不一致的会话立即失效。
- **会话**：最长 7 天，24 小时无操作失效。比其他应用的 30 天短，因为这里能直接修改数据。
- **登录限流**：沿用 luix-scheduler 的规则，每分钟每个地址最多失败 5 次、总共 30 次。
- **OIDC 通用性**：变量统一用 `OIDC_*`，任何标准 OIDC 服务都可使用。回调地址为 `/api/auth/callback`。

本地登录由 luix-go（v0.5.0 起）提供，与 luix-scheduler 共用：

- `auth.NewLocalHandler`：登录与限流。
- `account.AdmitSubject(auth.LocalSubject(username))`：local 模式的准入规则。
- `auth.LocalConfig.SecretKey` 与 `RevokeStaleSessions`：修改密码后旧会话失效。

---

## 5. 连接管理

### 5.1 两种来源

1. **界面添加**：存入自身数据库，密码用 AES-256-GCM 加密，密钥来自 `APP_SECRET_KEY`。
2. **环境变量预置**：适合写进 Compose。服务器、用户、密码和文件只能在环境变量里改，也不会写入数据库。名称、默认数据库、标识色可以在界面上改，还可以加上只读，改动存入 `preset_change`；环境变量里设置的只读不能在界面上关闭。默认数据库留空即恢复为环境变量里的值。

```bash
CONNECTION_MAIN_URL=postgres://postgres@postgres:5432/postgres
CONNECTION_MAIN_PASSWORD=secret      # 单独设置，不需要做 URL 转义
CONNECTION_MAIN_NAME=Main PostgreSQL # 可选
CONNECTION_MAIN_READ_ONLY=true       # 可选，默认 false

CONNECTION_VIDEO_URL=sqlite:///databases/video/video.db
```

接口永远不返回密码，只返回“已设置”。编辑时留空表示保持不变；修改了主机、端口或用户名时必须重新输入密码，防止把已存的密码发到别的服务器。

`APP_SECRET_KEY` 变化后旧密码无法解密，界面提示重新输入，不影响启动。

### 5.2 连接池

- 按“连接 + 数据库”建池，因为 PostgreSQL 的一个连接只能访问一个数据库。
- 每个池最多 4 个连接，5 分钟不用即关闭，不长期占用目标库的连接数。
- 连接配置修改或删除后，立即关闭对应的池。
- “断开连接”关闭该连接的所有池，并取消正在运行的脚本；再次打开时自动重连。
- SQL 编辑器每次执行使用独立连接，结束后关闭，避免 `SET` 等会话设置影响后续操作。

### 5.3 SQLite 文件

SQLite 没有网络端口，只能把文件所在目录挂载进容器。

- 只能打开 `SQLITE_ROOTS`（默认 `/databases`）下的文件，检查前先解析符号链接。
- 不允许打开本应用自己的数据库。
- **必须挂载目录，不能只挂载单个 `.db` 文件**。WAL 模式还需要旁边的 `-wal` 和 `-shm` 文件。
- 即使只读查询，WAL 模式通常也要能写 `-shm`，所以目录一般不能挂成 `:ro`，应使用连接的只读开关。
- 容器用户要有文件权限，README 说明如何用 Compose 的 `user:` 对应宿主机 UID。
- 只支持本机磁盘，不支持 NFS、SMB 等网络目录。
- 默认不新建文件，路径写错时报错，而不是产生一个空数据库。添加连接时勾选“文件不存在时创建”才会新建，且只能建在 `SQLITE_ROOTS` 内，不会覆盖已有文件；“测试连接”不会创建文件。

---

## 6. 安全

### 6.1 威胁与对策

| 风险 | 对策 |
| :--- | :--- |
| 未授权访问 | 除登录和健康检查外，所有接口都要求管理员会话 |
| 跨站请求 | `SameSite=Lax` Cookie，写操作用 Go 标准库的 `http.CrossOriginProtection` 校验来源 |
| 单元格内容触发脚本 | 只作为纯文本渲染，配置严格的 CSP，不预览 HTML 或 SVG |
| 标识符注入 | 表名、列名先和实际结构核对，再按方言加引号；值一律用参数传递 |
| 密码泄露 | 加密保存，不出现在接口、日志和错误信息里 |
| 通过 SQLite 读写任意文件 | 见 6.4 |
| 误操作 | 只读开关、执行前显示 SQL、危险语句二次确认 |

二次确认针对 `DROP`、`TRUNCATE` 以及没有 `WHERE` 的 `UPDATE` / `DELETE`。这只是提醒，不是安全边界。

**明确的边界**：管理员在可写连接上能做数据库账号允许的一切。例如 PostgreSQL 超级用户可以用 `COPY ... TO PROGRAM` 在数据库服务器上执行命令。README 要建议使用权限合适的数据库账号，并避免把服务直接暴露到公网。

### 6.2 只读连接

只读的作用是**防止误写**。需要严格保证时，应使用本身就没有写权限的数据库账号。

| 数据库 | 实现 | 仍然挡不住 |
| :--- | :--- | :--- |
| PostgreSQL | 每条语句单独放进 `BEGIN READ ONLY`，先执行一次 `SELECT 1`，最后总是回滚 | 高权限账号的 `COPY ... TO PROGRAM`、管理函数等 |
| MySQL | 先执行 `SET SESSION TRANSACTION READ ONLY`，再把每条语句单独放进 `START TRANSACTION READ ONLY`，最后回滚并关闭连接 | 自行改回读写模式的存储过程、`SELECT ... INTO OUTFILE` |
| SQLite | 以 `mode=ro` 打开，并启用 6.4 的授权器 | — |

已验证（2026-12-25，PostgreSQL 18、MySQL 8.4、`modernc.org/sqlite` v1.64.0）：

- 只设置 `default_transaction_read_only=on` **无效**，用户执行一句 `SET ... = off` 就能写入。
- 用上面的方式，`SET TRANSACTION READ WRITE` 和 `DO` 块里的 `COMMIT` 都会报错。
- 在只读事务里，超级用户的 `COPY ... TO PROGRAM` 仍能执行，所以上表单独列出。
- MySQL 只用只读事务**非常危险**：`DROP TABLE`、`CREATE TABLE` 会先自动提交事务，然后真正执行。加上会话级只读后，这些语句和 `TRUNCATE` 都会报错。
- MySQL 的存储过程如果只是 `COMMIT` 后写入，会被会话级只读挡住；如果它自己把会话改回读写，仍能写入。只有 `SELECT` 权限的账号可以挡住写入。
- SQLite 只设 `mode=ro` **不够**，`ATTACH` 和 `VACUUM INTO` 仍能创建新文件。

### 6.3 语句执行

- 后端按方言拆分语句，每次只向数据库发送一条，不启用驱动的多语句模式。拆分要正确处理引号、注释和 PostgreSQL 的 `$$`。支持 MySQL 的 `DELIMITER`。一次最多执行 5000 条语句。
- 同一次执行里的语句按顺序使用同一个连接，遇到错误即停止。用户可以自己写 `BEGIN` ... `COMMIT`。
- 执行结束时若仍有未提交的事务，自动回滚并明确提示。

### 6.4 SQLite 授权器

每个 SQLite 连接都注册授权器，拒绝 `ATTACH`，否则可以绕过 `SQLITE_ROOTS` 访问任意文件。

已验证：拒绝 `ATTACH` 后，`VACUUM INTO` 和普通 `VACUUM` 也会被拒绝，因为它们内部使用了 `ATTACH`。因此编辑器里不能执行 `VACUUM`；第二期如有需要，单独做一个“压缩数据库”按钮，使用专用连接执行。

### 6.5 浏览用的连接

浏览只读取数据，所以无论只读开关如何，浏览用的连接池一律以只读方式打开。行编辑、SQL 编辑器和新建数据库使用独立会话；连接设为只读时，编辑器的会话按 6.2 的方式打开，行编辑和新建数据库直接拒绝。

---

## 7. 数据库统一接口

三种数据库的差异只存在于 `internal/engine` 的实现里，业务层不判断数据库类型，而是读取能力标记。

```go
type Engine interface {
    // 以 internal/engine/engine.go 为准
    Capabilities()  // 是否有 schema、能否切换数据库
    Version()
    Databases()
    Schemas()
    Objects()       // 表、视图，含估算行数
    Table()         // 列、索引、外键、检查约束
    DDL()
    ReadRows()
    CountRows()
    ReadCell()

    Columns()        // 所有表的列名，用于补全
    BuildChanges()   // 行编辑的 SQL：带占位符的版本用于执行，带值的版本用于预览
    CreateDatabase() // 新建数据库的 SQL
    DropDatabase()   // 删除数据库的 SQL
    OpenSession()    // SQL 编辑器、行编辑与导出查询结果使用的独立连接
    OpenSnapshot()   // 导出表和 schema 使用的只读一致性快照
    Close()
}

type Session interface {
    Run()           // 执行一条语句，返回结果集、影响行数和提示
    Exec()          // 执行一条行编辑语句，返回匹配的行数
    Stream()        // 逐行读取一条查询的全部结果，用于导出
    InTransaction()
    Close()         // 回滚未提交的事务
}

type Snapshot interface {
    Version()
    Stream()        // 逐行读取一张表
    Dump()          // 按依赖顺序给出建库所需的语句，以及没有包含的内容
    Close()
}
```

| 差异 | PostgreSQL | MySQL | SQLite |
| :--- | :--- | :--- | :--- |
| 层级 | 数据库 → schema → 表 | 数据库 → 表 | 文件 → 表 |
| 结构来源 | `pg_catalog` | `information_schema` | `PRAGMA`、`sqlite_schema` |
| 建表语句 | 没有内置功能，按结构拼出 | `SHOW CREATE TABLE` | `sqlite_schema.sql` |
| 估算行数 | `pg_class.reltuples` | `TABLE_ROWS` | 无，按需精确统计 |
| 取消查询 | 发送取消请求 | 另开连接执行 `KILL QUERY`；只断开连接时，查询仍在服务器上运行（已验证） | 中断当前语句 |

PostgreSQL 的建表语句是拼出来的，第一期覆盖列、默认值、约束和索引，分区、继承等特殊情况注明“不完整”。

### 7.1 数据的表示

每个单元格按以下格式返回，前端不把数字转换成 JavaScript 的 `number`：

| 值 | 返回格式 |
| :--- | :--- |
| `NULL` | `null`，界面与空字符串明显区分 |
| 整数、小数、日期、JSON 等 | 数据库给出的原始文本 |
| 二进制 | `{ "kind": "binary", "size": 2048, "hex": "前 64 字节" }` |
| 超过 10,000 个字符的文本 | `{ "kind": "truncated", "size": 52341, "text": "开头部分" }`，点击后单独加载全文 |

- PostgreSQL、MySQL 使用文本格式取值，避免驱动转换。
- SQLite 每个单元格可以有不同类型。实测驱动会把 `DATETIME` 列里能识别的文本转成时间对象，从而改变原文，例如 `2026-01-02` 会变成带时分秒的时间。驱动没有关闭它的选项，处理办法（已验证）是让列变成表达式：
  - 数据浏览：查询 `+"列名"` 和 `typeof("列名")`。
  - SQL 编辑器：结果含日期类型的列时，把 `SELECT` 包成 `WITH _q(c1, ...) AS (用户的查询) SELECT +c1, ... FROM _q`。外层不保证保留排序，虽然实测保留，仍需用测试固定。`PRAGMA` 等无法包装的语句不受影响，因为它们的列没有日期类型。
- SQLite 的 `REAL` 是双精度浮点数，写入时超出精度的部分已经丢失，这不是显示造成的。
- 被截断的单元格必须先加载全文才能编辑，防止保存时丢失内容。

---

## 8. 主要功能的规则

### 8.1 数据浏览

- 默认每页 100 行，可选 50、100、500。多取一行判断是否有下一页，不自动执行 `COUNT(*)`。
- 总数先显示估算值，点击后才精确统计，同样受超时限制。
- 筛选由“列 + 条件 + 值”组成，值用参数传递。更复杂的条件到 SQL 编辑器里写。
- 没有指定排序时按主键排序，否则翻页可能重复或遗漏。

### 8.2 行编辑

- 用主键定位；没有主键时用所有列都非空的唯一索引；SQLite 普通表还可用 `rowid`。都没有则不能编辑，并说明原因。
- 修改先暂存在页面，点击保存时显示 SQL，确认后在一个事务里提交。
- `UPDATE` 同时比较被修改列的原值，每条语句必须正好影响 1 行，否则全部回滚，并提示数据已被别人修改。
- 视图第一期只能查看。
- 一次最多保存 1000 处修改。未保存时离开页面或关闭标签页会提示。

### 8.3 SQL 编辑器

- 每个结果默认最多返回 1000 行，每条语句超时 60 秒，均可在环境变量中调整。
- 不自动给 SQL 加 `LIMIT`，而是读够行数后停止并提示“结果已截断”。改写用户的 SQL 容易出错。
- 每次执行有一个编号，用于取消。页面关闭时也自动取消。
- 补全使用当前数据库的表名和列名。
- 有选中的文字时只执行选中部分，报错行号仍按整个编辑器计算。
- 危险语句（见 6.1）由后端识别，未确认时返回 409 `CONFIRM`，一条也不执行。
- SQLite 会话打开 `foreign_keys`。SQLite 默认关闭它，删除被引用的行时会留下无效引用。
- 历史显示当前连接最近 100 次执行，每次最多保存 20,000 个字符的 SQL。

### 8.4 新建与删除数据库

- PostgreSQL、MySQL：在数据库选择框旁点击新建，只填写名称，编码等使用服务器默认值。需要其他选项时，在 SQL 编辑器里写 `CREATE DATABASE`。
- SQLite：一个文件就是一个数据库，因此在添加连接时创建，见 5.3。
- **删除**：必须输入库名确认。连接默认使用的库和 MySQL 的系统库不能删除，否则连接本身会失效。
- PostgreSQL 不能删除仍有连接的库，因此删除前（包括在 SQL 编辑器里执行 `DROP DATABASE`）先关闭本程序对它的空闲连接。仍有其他程序连接时提示用户，确认后才用 `WITH (FORCE)` 强制断开。

### 8.5 导出

| 导出内容 | 格式 | 说明 |
| :--- | :--- | :--- |
| 表、视图 | CSV、SQL | 沿用当前的筛选和排序；视图的 SQL 只有定义 |
| 查询结果 | CSV | 只限单条语句；重新执行一次，取全部行 |
| 整个 schema（MySQL、SQLite 为整个库） | SQL | 可选结构、数据或两者 |

- **分两步**：先 `POST` 准备，有内容可下载时才返回编号，再由浏览器 `GET` 下载。这样语法错误等大多数问题能直接显示在对话框里，下载则由浏览器直接写入磁盘。编号只属于当前用户，只能用一次，1 分钟后失效。
- 边读边发送，不在内存或磁盘中保存整个结果。
- 导出始终使用只读连接，不写入历史。没有总时长限制，用户可以随时取消；浏览器 5 分钟不接收数据时中断，避免长期占用目标库的事务。
- CSV 中 `NULL` 为空字段，空字符串为 `""`，二进制为 `\x` 加十六进制。提供 UTF-8 BOM 选项。提供“防止公式执行”选项，用于在电子表格里打开不可信的数据。
- SQL 导出生成建表语句和 `INSERT`，PostgreSQL、MySQL 使用一致性快照。未包含的内容写在文件开头，完整的文件以 `-- The export is complete.` 结尾。
- 测试用真实的 `psql`、`mysql` 客户端把导出文件恢复到空库，再比较结构和数据。
- 中途失败时中断连接，让浏览器显示下载失败，而不是留下看似完整的文件。

---

## 9. 自身数据模型

`app_user`、`app_user_role` 沿用 luix-go 的表结构，`sessions` 沿用 scs 的 SQLite 存储。

**`db_connection`**

| 字段 | 说明 |
| :--- | :--- |
| `id` | TSID |
| `name` | 唯一名称 |
| `engine` | `postgres` / `mysql` / `sqlite` |
| `host`、`port`、`username`、`database_name` | SQLite 为空 |
| `file_path` | 仅 SQLite |
| `password_encrypted` | AES-256-GCM |
| `tls_mode`、`tls_ca` | `disable` / `require` / `verify-full`，可选 CA 证书 |
| `read_only` | 只读开关 |
| `color` | 界面标识色（red、amber、purple、blue），用来区分生产与测试环境；绿色只表示已连接 |
| `created_at`、`updated_at` | UTC |

**`preset_change`**：`connection_key`、`name`、`database_name`、`read_only`、`color`、`updated_at`，保存在界面上对预置连接的修改，空值表示沿用环境变量

**`query_history`**：`id`、`user_id`、`connection_key`、`database_name`、`source`（`editor` / `row_edit` / `create_database`）、`sql_text`、`status`、`row_count`、`duration_ms`、`error`、`created_at`

**`saved_query`**：`id`、`user_id`、`name`、`engine`、`sql_text`、`created_at`、`updated_at`

**`workspace`**：`user_id`、`connection_key`、`tabs`（JSON，含 SQL）、`updated_at`，每个用户每个连接一行，删除连接时一起删除

- `connection_key` 是连接 ID 或 `env:<名称>`，这样预置连接也能记录历史。
- 历史里的 SQL 可能含敏感数据，默认保留 30 天，设为 `0` 则完全不记录。行编辑只记录带占位符的 SQL，不记录值。
- 以后增加多用户时，新增 `connection_grant` 表即可。现在读取目标库都经过 `internal/service` 的同一个 `open` 函数，以后在那里加入授权检查；第一期只要求是管理员。

---

## 10. 接口

除健康检查外，均以 `/api` 开头。`{c}` 是连接标识，数据库、schema、表名放在查询参数或请求体里，避免特殊字符影响路径。

| 方法与路径 | 用途 |
| :--- | :--- |
| `GET /auth/config`、`GET` / `POST /auth/login`、`GET /auth/callback`、`POST /auth/logout`、`POST /auth/backchannel-logout` | 登录，公开。会话被收回后 `/api` 返回 401，但 `/api/auth/` 仍可使用，所以能重新登录 |
| `GET /users/me`、`PATCH /users/me`、`GET /time-zones` | 当前用户，个人时区与时间格式 |
| `GET/POST /connections`、`PUT/DELETE /connections/{c}` | 连接管理 |
| `POST /connections/test` | 测试连接，返回版本和数据库列表，供选择默认数据库 |
| `POST /connections/{c}/disconnect` | 断开连接 |
| `GET /sqlite-files` | `SQLITE_ROOTS` 下的 SQLite 文件，供添加连接时选择 |
| `GET /connections/{c}/overview`、`/schemas`、`/objects` | 版本、数据库列表与目录树 |
| `GET /connections/{c}/table` | 表结构与建表语句 |
| `POST /connections/{c}/rows/query`、`/rows/count` | 查询数据、精确统计行数 |
| `POST /connections/{c}/rows/cell` | 单元格全文或二进制下载 |
| `POST /connections/{c}/rows/preview`、`/rows/apply` | 预览、提交修改 |
| `POST/DELETE /connections/{c}/databases` | 新建、删除数据库 |
| `GET /connections/{c}/completion` | 补全用的表名和列名 |
| `POST /connections/{c}/execute` | 执行 SQL，逐条返回结果（NDJSON） |
| `POST /executions/{id}/cancel` | 取消执行 |
| `POST /connections/{c}/export` | 准备导出，返回编号 |
| `GET /exports/{id}` | 下载一次 |
| `GET/DELETE /connections/{c}/history` | 查看、清空自己在该连接上的历史 |
| `GET/PUT /connections/{c}/tabs` | 读取、保存自己在该连接上打开的标签页 |
| `/saved-queries` 增删改查 | 收藏 |
| `GET /health` | 健康检查，不访问目标库，不需要登录 |

目标库的错误和超时返回 422，不用 502、504，因为部分反向代理会把它们换成自己的错误页。

错误沿用 luix-go 的 `{error, message}`，数据库报错额外包含错误码和出错位置，便于定位。另有 `CONFIRM`（409，需要确认）、`CONFLICT`（409，数据已被别人修改）、`READ_ONLY`（403，只读连接）。

---

## 11. 界面

- **左侧**：数据库、schema 选择与目录树，支持搜索表名。默认数据库在连接的编辑弹窗里选择。
- **右侧**：标签页，可同时打开多个表和 SQL 编辑器。表页面分为 Data、Structure、DDL。
- 顶部始终显示当前连接的名称、标识色和只读标记，减少操作错库；点击名称可切换连接。
- 手机上目录树收进抽屉，可以浏览数据和执行 SQL，不针对大量编辑优化。
- 打开的标签页和编辑器里的 SQL 按用户和连接保存在 DB Admin 的数据库，换浏览器也在，停止输入约一秒后自动保存；关闭标签页即删除。SQL 原样保存，可能含敏感数据，只有本人能读取。查询结果和未保存的行修改不保留。服务器没收到时，暂存在浏览器的 `sessionStorage`。

---

## 12. 配置与部署

| 变量 | 默认值 | 说明 |
| :--- | :--- | :--- |
| `APP_SECRET_KEY` | 必填 | 加密连接密码，需要备份 |
| `AUTH_MODE` | `oidc` | `oidc` / `local`；`docker-compose.standalone.yml` 默认 `local` |
| `ADMIN_USERNAME` | `admin` | local 模式 |
| `ADMIN_PASSWORD` | local 必填 | |
| `ADMIN_EMAILS` | 空 | 逗号分隔；留空时由身份服务的 `luix-db-admin:admin` 角色决定谁能登录 |
| `OIDC_ISSUER_URI`、`OIDC_CLIENT_ID`、`OIDC_CLIENT_SECRET` | oidc 必填 | |
| `APP_URL` | `http://localhost:3040` | 用于生成 OIDC 回调地址 |
| `CONNECTION_<KEY>_*` | — | 预置连接，见 5.1 |
| `SQLITE_ROOTS` | `/databases` | 逗号分隔 |
| `QUERY_TIMEOUT_SEC` | `60` | |
| `QUERY_MAX_ROWS` | `1000` | |
| `HISTORY_RETENTION_DAYS` | `30` | `0` 表示不记录 |
| `DATA_DIR` | `/data` | |
| `TZ` | `UTC` | |

两种部署方式：

- `docker-compose.yml`：正式部署，OIDC 登录，加入外部网络 `luixtech-net`，预置共享 PostgreSQL 的连接。
- `docker-compose.standalone.yml`：单独运行，默认本地登录。

容器默认使用非 root 用户。内存目标为空闲时低于 50 MB，实测容器刚启动时约 8 MB；直接运行程序时，浏览和导出之后常驻内存约 28 MB。

**部署位置**：已替换 luix-infra 中的 Adminer，并从 luix-infra 拆出，用本仓库的 `docker-compose.yml` 单独部署，发布时不影响共享的 PostgreSQL 和 Logto。

---

## 13. 开源许可

本项目计划使用 Apache License 2.0。

图标使用 `@remixicon/react`（Remix Icon License 1.0：可以免费用在应用里，不能用作 logo），不需要在界面里署名。

不要引入 `solar-icon-set`：它是 GPL-3.0，会被打包进前端，与 Apache 2.0 的说法冲突。`@luixtech/ui` 从 0.4.0 起已不再使用它，因此本项目要求 0.4.0 及以上。CI 增加依赖许可证检查，防止以后再次引入。

---

## 14. 测试

- **引擎**：同一套测试在三种数据库上运行，PostgreSQL 与 MySQL 用 Testcontainers。
- **数据准确性**：`BIGINT` 边界值、高精度小数、`NULL` 与空字符串、二进制、时区、emoji、SQLite 混合类型，写入后读出必须一致。
- **特殊名称**：含引号、空格、中文和关键字的表名与列名。
- **安全**：6.2 与 6.4 的每一种绕过方式都写成测试，另测未登录访问全部接口。
- **语句拆分**：单元测试加 Go fuzzing。
- **界面**：用 Playwright 覆盖登录、浏览、编辑、执行、导出。

---

## 15. 实施顺序

| 阶段 | 内容 | 完成标准 |
| :--- | :--- | :--- |
| 0. 准备 | 解决图标许可证；本地登录移到 luix-go；验证 MySQL 只读与取消、SQLite 原文读取 | 已完成（2026-12-25）：luix-go v0.5.0、luix-ui 0.4.0 已发布 |
| 1. 骨架 | 配置、双模式登录、自身数据库、CI、镜像 | 已完成（2026-12-25）：两种模式都能登录 |
| 2. 浏览 | 连接管理、三种引擎的结构与数据读取 | 已完成（2026-12-25）：三种数据库都能浏览 |
| 3. 编辑与 SQL | 行编辑、SQL 编辑器、取消、历史、新建数据库 | 已完成（2026-12-25）：数据准确性与安全测试通过 |
| 4. 导出与发布 | 导出、README、截图、首个版本 | 功能与文档已完成（2026-12-25）；待发布首个版本，并与 Adminer 并行试用 |

---

## 16. 已确认的决定

2026-12-25：

1. 图标库不用 `solar-icon-set`（第 13 节）。当时换成了 `@solar-icons/react`，2026-12-31 又换成 `@phosphor-icons/react`。
2. 本地登录移到 luix-go，与 luix-scheduler 共用（第 4 节）。
3. 建表、改表放在第二期，第一期通过 SQL 编辑器手写。
