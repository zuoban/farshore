# Farshore 维护经验

## 依赖安装与构建

- 锁文件固定包的内容，安装时仍可能执行包声明的脚本。开发、CI 和 Docker 都用 `npm ci --ignore-scripts` 安装，再显式构建。升级依赖时检查锁文件中的下载来源、完整性摘要和 `hasInstallScript`，核对脚本的实际用途。
- 验证依赖变更时用干净目录安装并运行 `make frontend-build`。已有的 `node_modules` 或 `web/dist` 可能掩盖缺失的依赖。Go 会嵌入构建产物，因此要先构建前端再测试 Go。
- 遇到 GitHub Actions 的 Node.js 弃用警告，先查对应 Action 的 `action.yml` 中的 `runs.using`。`setup-node` 的 `node-version` 只控制项目构建用的 Node.js。升级 Action 时核对官方发布标签对应的完整提交 SHA、运行器最低版本和缓存默认值，再检查 CI 日志中的构建版本和警告。

## 请求参数与版本号

- `URL.Query()` 会忽略部分格式错误的参数，Gin 读取单值时会取第一个值。业务请求先鉴权，再由 `checkQuery` 检查编码以及 `workspace` 和 `revision` 的唯一性。路由用 `uniqueQueryParams` 声明其他单值参数，测试同值重复、不同值重复、空值和编码后同名的键。
- URL 版本号统一用 `queryRevision` 解析。省略可以表示读取最新数据，显式 `0`、空串或溢出不能降级成省略。删除商品和按序号报价还要求提供版本号。改动时一起检查报价、CSV、采购标签和删除接口的 `400`、`409`、`428` 响应。
- JSON 解码时，后出现的同名键可能覆盖前值。保护写入的版本号要保留字段是否出现的信息。测试重复键用 `json.RawMessage` 构造原始请求，并确认失败后原记录和版本都没变化。

## 金额和历史数据

- 金额进入浮点数后，转回十进制也找不回丢失的位数。订单利润用原始十进制值计算，在展示时舍入。回归用例要同时覆盖 `30.00499999999999999` 和 `30.005`，分别应显示 `30.00` 和 `30.01`。
- 采购明细分组后，表格位置可能与保存时的行号不同。按原行号关联图片，区分已保存的空图和没有快照的旧单。用 `TestPurchaseOrderGroupsProductsInDetailsAndExcel` 和 `TestPurchaseOrderHistory` 回读实际工作簿检查图片归属。
- Farshore 将 SQLite 连接池限制为一个连接。用同一事务读完快照，释放连接后再生成 Excel 或发送响应。`sql.RawBytes` 只在当前行有效，需要跨行保留的内容先复制，写临时文件的内容在读取下一行前写完。
