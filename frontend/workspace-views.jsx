import { ArrowRightIcon, FileSpreadsheetIcon, PlusIcon, TagIcon } from "lucide-react";
import { createRef } from "react";
import { flushSync } from "react-dom";
import { createRoot } from "react-dom/client";
import { Alert, AlertDescription, StatusAlert } from "./components/ui/alert.jsx";
import { Badge } from "./components/ui/badge.jsx";
import { Button } from "./components/ui/button.jsx";
import { Card, cardClass } from "./components/ui/card.jsx";
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyTitle } from "./components/ui/empty.jsx";
import { FieldDescription } from "./components/ui/field.jsx";
import { InputGroup, InputGroupAddon, InputGroupButton, InputGroupInput } from "./components/ui/input-group.jsx";
import { NativeSelect } from "./components/ui/native-select.jsx";
import { Textarea } from "./components/ui/textarea.jsx";
import { EditorField } from "./editor-fields.jsx";
import { Disclosure } from "./workspace-controls.jsx";
import { LoginForm, OrderProfitForm, ProductForm, PurchaseFilters, PurchaseForm } from "./workspace-forms.jsx";

function LoginView() {
  return (
    <section id="login-view" className="login-view" hidden>
      <Card className="login-card">
        <a className="brand" href="/" aria-label="Farshore 远岸"><span className="brand-mark" aria-hidden="true" /><span>Farshore <small>远岸</small></span></a>
        <h1>进入工作台</h1>
        <p className="login-intro">输入访问码，继续管理跨境商品与定价</p>
        <LoginForm />
      </Card>
    </section>
  );
}

function ProductsView() {
  return (
    <section id="products" className="view" aria-labelledby="products-title">
      <header className="page-header">
        <div><h1 id="products-title" tabIndex={-1}>商品档案</h1><p>管理商品资料、SKU 采购成本和默认物流参数</p></div>
        <div className="table-actions">
          <input id="product-archive-file" form="product-import-form" name="archive" type="file" accept=".zip,application/zip" aria-label="选择 ZIP 商品包" hidden />
          <Button type="button" variant="outline" id="import-products" busyIndicator busyLabel="正在导入…">导入 ZIP</Button>
          <Button asChild>
            <a href="#products/new" data-pinyin="xin jian shang pin"><PlusIcon className="icon" aria-hidden="true" />新建商品</a>
          </Button>
        </div>
      </header>
      <div id="catalog" />
    </section>
  );
}

function CategoriesView() {
  return (
    <section id="categories" className="view" aria-labelledby="categories-title" hidden>
      <header className="page-header">
        <div><h1 id="categories-title" tabIndex={-1}>商品分类</h1></div>
        <Button type="button" data-action="new-category"><PlusIcon className="icon" aria-hidden="true" />添加分类</Button>
      </header>
      <div id="category-list" />
    </section>
  );
}

function ProductRequired({ id, href, children }) {
  return (
    <Empty id={id} className={cardClass} hidden>
      <EmptyHeader>
        <EmptyTitle as="h2" className="tw:text-[20px] tw:font-semibold">先添加一个商品</EmptyTitle>
        <EmptyDescription className="tw:text-body">{children}</EmptyDescription>
      </EmptyHeader>
      <EmptyContent className="tw:mt-2">
        <Button variant="outline" asChild><a href={href}>新建商品 <ArrowRightIcon className="icon" aria-hidden="true" /></a></Button>
      </EmptyContent>
    </Empty>
  );
}

function PricingView() {
  return (
    <section id="pricing" className="view" aria-labelledby="pricing-title" hidden>
      <header className="page-header"><div><h1 id="pricing-title" tabIndex={-1}>商品定价</h1><p>按 SKU 比较各平台的建议售价、成本和预计利润</p></div></header>
      <ProductRequired id="pricing-empty" href="#products/new?from=pricing">定价需要 SKU 采购成本、外箱尺寸和装箱数</ProductRequired>
      <div id="pricing-content" hidden>
        <Card className="selectors">
          <div className="tw:min-w-0" data-catalog-field><select id="quote-product" hidden /></div>
          <div className="tw:min-w-0" data-catalog-field><select id="quote-sku" hidden /></div>
        </Card>
        <StatusAlert id="quote-status" className="quote-status" hidden />
        <div id="quote-results" hidden>
          <Card as="dl" className="metrics quote-metrics tw:shadow-none">
            <div><dt>单箱体积</dt><dd><span id="quote-cbm">0</span> <small>m³</small></dd></div>
            <div><dt>装箱数</dt><dd><span id="quote-units">0</span> <small>件/箱</small></dd></div>
            <div><dt>单件采购成本</dt><dd><span id="quote-purchase">0</span> <small>CNY</small></dd></div>
          </Card>
          <Card>
            <div className="surface-bar">
              <h2 id="quote-list-title">平台定价</h2>
              <div className="table-actions">
                <Button id="quote-export" type="button" variant="outline" busyIndicator busyLabel="正在导出报价" hidden>导出商品全部 SKU</Button>
                <Button variant="ghost" asChild>
                  <a href="#markets">管理市场与平台 <ArrowRightIcon className="icon" aria-hidden="true" /></a>
                </Button>
              </div>
            </div>
            <StatusAlert id="quote-export-status" role="alert" className="tw:mx-4 tw:mb-4 tw:w-auto" hidden />
            <div id="quote-table" hidden />
            <Empty id="no-profiles" className="tw:min-h-44" hidden>
              <EmptyHeader>
                <EmptyTitle as="h3" className="tw:text-[20px] tw:font-semibold">还没有市场配置</EmptyTitle>
                <EmptyDescription className="tw:text-body">添加市场平台的币种、海运费和平台费率</EmptyDescription>
              </EmptyHeader>
              <EmptyContent className="tw:mt-2">
                <Button variant="outline" type="button" data-action="new-market">添加市场平台</Button>
              </EmptyContent>
            </Empty>
          </Card>
          <Disclosure className="formula" label="查看定价公式">
            <p>单件海运费 = 外箱长 × 宽 × 高（cm³）÷ 1,000,000 × 该市场平台的每立方米海运费 ÷ 装箱数。</p>
            <p>市场币种成本 =（采购成本 + 单件海运费 + 单件固定成本）÷ 汇率。</p>
            <p>最低折后售价 = 市场币种成本 ÷（1 − 平台费率 − 目标利润率）。建议标价 = 最低折后售价 ÷（1 − 平台折扣），两步均按市场金额小数位向上取整。折后售价按金额小数位四舍五入，平台费和利润均以折后售价计算。</p>
          </Disclosure>
        </div>
      </div>
    </section>
  );
}

function OrderProfitView() {
  return (
    <section id="order-profit" className="view" aria-labelledby="order-profit-title" hidden>
      <header className="page-header">
        <div><h1 id="order-profit-title" tabIndex={-1}>订单利润</h1><p>用实际到账金额和各 SKU 的销售数量计算整单利润</p></div>
      </header>
      <ProductRequired id="order-profit-empty" href="#products/new">订单成本取自商品档案中的 SKU 采购成本</ProductRequired>
      <OrderProfitForm />
    </section>
  );
}

function PurchaseOrdersView({ dates }) {
  return (
    <section id="purchase-orders" className="view" aria-labelledby="purchase-orders-title" hidden>
      <header className="page-header">
        <div><h1 id="purchase-orders-title" tabIndex={-1}>采购单</h1></div>
        <Button asChild>
          <a href="#purchase-orders/new" data-pinyin="xin jian cai gou dan"><PlusIcon className="icon" aria-hidden="true" />新建采购单</a>
        </Button>
      </header>
      <Card>
        <PurchaseFilters dates={dates} />
        <StatusAlert id="purchase-list-status" variant="loading"
          className="purchase-status tw:rounded-none tw:border-0 tw:bg-transparent tw:text-inherit" hidden>
          正在读取采购单…
        </StatusAlert>
        <Alert id="purchase-list-error" variant="destructive"
          className="purchase-status tw:block tw:rounded-none tw:border-0 tw:wrap-anywhere" hidden />
        <div id="purchase-table" hidden />
        <div id="purchase-pages" hidden />
        <Empty id="purchase-empty" className="tw:min-h-44" hidden>
          <EmptyTitle as="h2" id="purchase-empty-title" className="tw:text-[20px] tw:font-semibold" />
        </Empty>
      </Card>
    </section>
  );
}

function PurchaseEditorView({ dateRef }) {
  return (
    <section id="purchase-editor" className="view" aria-labelledby="purchase-editor-title" hidden>
      <header className="editor-header">
        <Button variant="ghost" className="back-link" asChild>
          <a href="#purchase-orders"><ArrowRightIcon className="icon" aria-hidden="true" />返回采购单</a>
        </Button>
        <h1 id="purchase-editor-title" tabIndex={-1}>新建采购单</h1>
        <div id="purchase-export-actions" className="table-actions" hidden>
          <Button id="export-purchase-customs" type="button" variant="outline" busyIndicator hidden>
            <FileSpreadsheetIcon className="icon tw:group-aria-busy/button:hidden" aria-hidden="true" />导出海关清单
          </Button>
          <Button id="export-purchase-labels" type="button" variant="outline" busyIndicator hidden>
            <TagIcon className="icon tw:group-aria-busy/button:hidden" aria-hidden="true" />导出标签
          </Button>
        </div>
      </header>
      <StatusAlert id="purchase-load-status" className="quote-status" hidden />
      <PurchaseForm dateRef={dateRef} />
    </section>
  );
}

function MarketsView() {
  return (
    <section id="markets" className="view" aria-labelledby="markets-title" hidden>
      <header className="page-header">
        <div><h1 id="markets-title" tabIndex={-1}>市场与平台</h1><p>为各销售渠道设置币种、海运费、平台费用、折扣和目标利润率</p></div>
        <Button type="button" data-action="new-market"><PlusIcon className="icon" aria-hidden="true" />添加市场平台</Button>
      </header>
      <Card>
        <div className="surface-bar">
          <h2 id="market-list-title">
            定价配置<span id="market-count" className="list-count" />
          </h2>
          <Button variant="ghost" asChild>
            <a href="#rates">管理汇率 <ArrowRightIcon className="icon" aria-hidden="true" /></a>
          </Button>
        </div>
        <div id="market-table" hidden />
        <Empty id="markets-empty" hidden>
          <EmptyHeader>
            <EmptyTitle as="h3" className="tw:text-[20px] tw:font-semibold">还没有市场配置</EmptyTitle>
            <EmptyDescription className="tw:text-body">同一市场内的各平台可以使用不同的定价参数</EmptyDescription>
          </EmptyHeader>
          <EmptyContent className="tw:mt-2">
            <Button type="button" variant="outline" data-action="new-market">
              添加第一个市场平台 <ArrowRightIcon className="icon" aria-hidden="true" />
            </Button>
          </EmptyContent>
        </Empty>
      </Card>
    </section>
  );
}

function RatesView() {
  return (
    <section id="rates" className="view" aria-labelledby="rates-title" hidden>
      <header className="page-header">
        <div><h1 id="rates-title" tabIndex={-1}>汇率</h1><p>平台按币种共享汇率，自动同步每 10 分钟从 Coinbase 尝试更新</p></div>
        <Button type="button" data-action="new-rate"><PlusIcon className="icon" aria-hidden="true" />添加币种</Button>
      </header>
      <Card>
        <div className="surface-bar">
          <h2 id="rate-list-title">币种汇率</h2>
          <Button id="sync-rates" type="button" variant="outline" busyIndicator busyLabel="正在同步…" disabled>立即同步</Button>
        </div>
        <div id="rate-table" />
      </Card>
    </section>
  );
}

function ShippingMarksView() {
  return (
    <section id="shipping-mark" className="view" aria-labelledby="shipping-mark-title" hidden>
      <header className="page-header">
        <div><h1 id="shipping-mark-title" tabIndex={-1}>唛头配置</h1><p>按目的地分别保存外箱唛头</p></div>
        <Button id="add-shipping-mark" type="button" data-action="new-shipping-mark" disabled>
          <PlusIcon className="icon" aria-hidden="true" />添加唛头
        </Button>
      </header>
      <StatusAlert id="shipping-mark-status" className="quote-status" hidden />
      <Card>
        <div className="surface-bar">
          <h2 id="shipping-mark-list-title">
            全部唛头<span id="shipping-mark-count" className="list-count" />
          </h2>
          <Button id="shipping-mark-retry" type="button" variant="outline" hidden>重新读取</Button>
        </div>
        <div id="shipping-mark-table" hidden />
        <Empty id="shipping-mark-empty" className="tw:min-h-44" hidden>
          <EmptyHeader>
            <EmptyTitle as="h3" className="tw:text-[20px] tw:font-semibold">还没有唛头</EmptyTitle>
            <EmptyDescription className="tw:text-body">为菲律宾、泰国等目的地保存各自的外箱唛头</EmptyDescription>
          </EmptyHeader>
        </Empty>
      </Card>
    </section>
  );
}

function MCPView() {
  return (
    <section id="mcp" className="view" aria-labelledby="mcp-title" hidden>
      <header className="page-header">
        <div><h1 id="mcp-title" tabIndex={-1}>MCP 配置</h1><p>连接 MCP 客户端，查询和维护商品、市场与汇率</p></div>
      </header>
      <div className="mcp-layout">
        <Card as="section" className="mcp-panel" aria-labelledby="mcp-access-title">
          <div className="mcp-panel-head">
            <h2 id="mcp-access-title">访问凭据</h2>
            <Badge id="mcp-state" variant="secondary">读取中</Badge>
          </div>
          <p id="mcp-state-description" className="mcp-hint">正在读取 MCP 状态。</p>
          <div id="mcp-secret" hidden>
            <EditorField id="mcp-token" label="新 token" className="mcp-secret tw:gap-2">
              <InputGroup className="tw:flex-wrap tw:bg-rail">
                <InputGroupInput id="mcp-token" className="tw:flex-[1_1_9rem] tw:font-mono" type="password"
                  readOnly autoComplete="off" spellCheck={false} aria-describedby="mcp-secret-hint" />
                <InputGroupAddon align="inline-end" className="tw:ml-auto tw:flex-wrap">
                  <InputGroupButton id="mcp-toggle-token" aria-controls="mcp-token">显示</InputGroupButton>
                  <InputGroupButton data-mcp-copy="mcp-token">复制 token</InputGroupButton>
                </InputGroupAddon>
              </InputGroup>
              <FieldDescription id="mcp-secret-hint">请现在保存。刷新页面后需重新生成才能取得新的 token。</FieldDescription>
            </EditorField>
          </div>
          <div className="mcp-actions">
            <Button id="mcp-generate" type="button" busyIndicator hidden><span id="mcp-generate-label">生成并启用</span></Button>
            <Button id="mcp-revoke" type="button" variant="ghost-destructive" busyIndicator hidden>撤销 token</Button>
            <Button id="mcp-retry" type="button" variant="outline" busyIndicator hidden>重新读取状态</Button>
          </div>
        </Card>
        <Card as="section" className="mcp-panel" aria-labelledby="mcp-client-title">
          <div className="mcp-panel-head"><h2 id="mcp-client-title">连接客户端</h2></div>
          <p className="mcp-hint">在 MCP 客户端添加远程服务器，选择 <strong>Streamable HTTP</strong>，填入以下地址和请求头。</p>
          <EditorField id="mcp-url" label="服务器地址" className="mcp-field tw:gap-2">
            <InputGroup className="tw:flex-wrap tw:bg-rail">
              <InputGroupInput id="mcp-url" className="tw:flex-[1_1_9rem] tw:font-mono" type="text" readOnly spellCheck={false} />
              <InputGroupAddon align="inline-end" className="tw:ml-auto">
                <InputGroupButton data-mcp-copy="mcp-url">复制地址</InputGroupButton>
              </InputGroupAddon>
            </InputGroup>
          </EditorField>
          <EditorField id="mcp-header" label="Authorization 请求头的值" className="mcp-field tw:gap-2">
            <InputGroup className="tw:flex-wrap tw:bg-rail">
              <InputGroupInput id="mcp-header" className="tw:flex-[1_1_13rem] tw:font-mono" type="text"
                defaultValue="Bearer <你的 token>" readOnly spellCheck={false} />
              <InputGroupAddon align="inline-end" className="tw:ml-auto tw:has-[>button[hidden]]:hidden">
                <InputGroupButton id="mcp-copy-header" data-mcp-copy="mcp-header" hidden>复制请求头的值</InputGroupButton>
              </InputGroupAddon>
            </InputGroup>
          </EditorField>
          <Disclosure className="mcp-example" label="OpenCode 配置示例">
            <p className="mcp-hint">把这段配置合并到 <code>opencode.jsonc</code>，并为运行 OpenCode 的进程设置 <code>FARSHORE_MCP_TOKEN</code>。</p>
            <Textarea id="mcp-example-code" rows={12} readOnly spellCheck={false} aria-label="OpenCode JSON 配置示例" />
            <div className="mcp-actions"><Button type="button" variant="outline" data-mcp-copy="mcp-example-code">复制 JSON</Button></div>
          </Disclosure>
        </Card>
      </div>
    </section>
  );
}

export function SKULabelPages({ pages }) {
  return pages.map((page) => (
    <div key={page[0].source} className="sku-label-page">
      {page.map(({ title, source, filename }) => (
        <Card key={source} className="sku-label-card tw:grid tw:grid-cols-1 tw:content-start tw:justify-items-center tw:gap-2 tw:p-3 tw:border-solid tw:border-control-line tw:bg-white tw:text-black tw:text-center tw:wrap-anywhere">
          <img className="tw:block tw:max-w-full tw:max-h-75" src={source} alt={`SKU ${title}`} />
          <Button asChild variant="outline" className="sku-label-screen">
            <a href={source} download={filename} aria-label={`下载 SKU ${title} 标签 PNG`}>下载 PNG</a>
          </Button>
        </Card>
      ))}
    </div>
  ));
}

function SKULabelsView() {
  return (
    <section id="sku-labels" className="view" aria-labelledby="sku-labels-title" hidden>
      <header className="editor-header sku-label-screen">
        <Button variant="ghost" className="back-link" asChild>
          <a id="sku-label-back" href="#products"><ArrowRightIcon className="icon" aria-hidden="true" />返回商品</a>
        </Button>
        <div>
          <h1 id="sku-labels-title" tabIndex={-1}>SKU 标签</h1>
          <p id="sku-label-product" hidden />
        </div>
        <Button id="print-sku-labels" type="button" disabled>打印标签</Button>
      </header>
      <Card id="sku-label-controls" className="sku-label-controls sku-label-screen" hidden>
        <EditorField id="sku-label-selection" label="标签范围" className="tw:w-full tw:max-w-100">
          <NativeSelect id="sku-label-selection" aria-describedby="sku-label-format" />
        </EditorField>
        <FieldDescription id="sku-label-format" className="tw:pb-2">PNG 472 × 472 px · A4 每页最多 8 张</FieldDescription>
      </Card>
      <StatusAlert id="sku-label-status" className="quote-status sku-label-screen" hidden />
      <div id="sku-label-output" />
    </section>
  );
}

function ProductEditorView() {
  return (
    <section id="product-editor" className="view" aria-labelledby="product-editor-title" hidden>
      <header className="editor-header">
        <Button variant="ghost" className="back-link" asChild>
          <a id="product-back" href="#products"><ArrowRightIcon className="icon" aria-hidden="true" /><span>返回商品档案</span></a>
        </Button>
        <h1 id="product-editor-title" tabIndex={-1}>新建商品</h1>
      </header>
      <StatusAlert id="product-editor-status" className="notice" hidden />
      <Alert id="product-conflict" variant="destructive" className="tw:mb-4 tw:block tw:p-4" role="group" hidden>
        <AlertDescription id="product-conflict-message" role="status" />
        <div className="table-actions tw:mt-2">
          <Button id="load-latest-product" type="button" variant="outline">载入最新版本</Button>
          <Button id="view-conflict-draft" type="button" variant="ghost" hidden>查看保留的草稿</Button>
        </div>
      </Alert>
      <ProductForm />
    </section>
  );
}

export function mountWorkspaceViews() {
  const dates = { from: createRef(), to: createRef(), date: createRef() };
  flushSync(() => {
    createRoot(document.getElementById("login-mount")).render(<LoginView />);
    createRoot(document.getElementById("workspace-views")).render(
      <>
        <StatusAlert id="notice" variant="success" className="notice" hidden />
        <ProductsView />
        <CategoriesView />
        <PricingView />
        <OrderProfitView />
        <PurchaseOrdersView dates={dates} />
        <PurchaseEditorView dateRef={dates.date} />
        <MarketsView />
        <RatesView />
        <ShippingMarksView />
        <MCPView />
        <SKULabelsView />
        <ProductEditorView />
      </>,
    );
  });
  return () => Object.values(dates).forEach((picker) => picker.current?.close());
}
