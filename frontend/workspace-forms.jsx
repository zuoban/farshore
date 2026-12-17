import { ArrowRightIcon, PlusIcon, TagIcon } from "lucide-react";
import { StatusAlert } from "./components/ui/alert.jsx";
import { Badge } from "./components/ui/badge.jsx";
import { Button } from "./components/ui/button.jsx";
import { Card } from "./components/ui/card.jsx";
import { Empty, EmptyDescription } from "./components/ui/empty.jsx";
import { FieldDescription, FieldSet } from "./components/ui/field.jsx";
import { Input } from "./components/ui/input.jsx";
import { Kbd } from "./components/ui/kbd.jsx";
import { NativeSelect, NativeSelectOption } from "./components/ui/native-select.jsx";
import { Textarea } from "./components/ui/textarea.jsx";
import { EditorField, FormError, NumberField } from "./editor-fields.jsx";
import { PurchaseDatePicker } from "./purchase-date-picker.jsx";

export function LoginForm() {
  return (
    <form id="login-form">
      <EditorField id="login-code" label="访问码">
        <Input id="login-code" name="code" type="password" autoComplete="current-password" maxLength={1024} required />
      </EditorField>
      <FormError id="login-error" />
      <Button type="submit" busyIndicator>登录 <ArrowRightIcon className="icon tw:group-aria-busy/button:hidden" aria-hidden="true" /></Button>
    </form>
  );
}

export function OrderProfitForm() {
  return (
    <form id="order-profit-form" className="tw:grid tw:gap-4" hidden>
      <Card as="section" className="profit-panel" aria-labelledby="profit-settlement-title">
        <h2 id="profit-settlement-title">到账与费用</h2>
        <div className="profit-fields">
          <NumberField name="received" label="实际到账金额" max={1000000000000} placeholder="0.00"
            required aria-describedby="profit-settlement-note" />
          <EditorField id="profit-currency" label="到账币种">
            <NativeSelect id="profit-currency" name="currency" required />
          </EditorField>
          <EditorField id="profit-market" label="市场平台（选填）">
            <NativeSelect id="profit-market" name="marketId" aria-describedby="profit-settlement-note" />
          </EditorField>
          <NumberField name="extraCostCny" label="额外成本（CNY，选填）" max={1000000000000} placeholder="0.00"
            aria-describedby="profit-settlement-note" />
        </div>
        <FieldDescription id="profit-settlement-note">请填写平台扣费后的实际到账金额。选择市场平台会计入配置的海运费和单件固定成本，其他未计入的支出可填入额外成本。</FieldDescription>
      </Card>
      <Card as="section" className="profit-lines-panel" aria-labelledby="profit-lines-title">
        <div className="surface-bar">
          <h2 id="profit-lines-title">SKU 明细</h2>
          <Button id="add-profit-line" variant="outline" type="button"><PlusIcon className="icon" aria-hidden="true" />添加 SKU</Button>
        </div>
        <div id="profit-lines" />
      </Card>
      <div className="tw:flex tw:gap-2">
        <Button id="calculate-profit" type="submit" busyIndicator>计算利润</Button>
        <Button id="reset-profit" variant="ghost" type="button">清空</Button>
      </div>
      <StatusAlert id="profit-status" className="quote-status" hidden />
      <section id="profit-result" aria-labelledby="profit-result-title" aria-live="polite" hidden>
        <h2 id="profit-result-title">计算结果</h2>
        <Card as="dl" className="metrics profit-metrics tw:shadow-none">
          <div><dt>到账折合</dt><dd><span id="profit-received" /> <small>CNY</small></dd></div>
          <div><dt>订单总成本</dt><dd><span id="profit-cost" /> <small>CNY</small></dd></div>
          <div id="profit-total"><dt>订单利润</dt><dd><span id="profit-amount" /> <small>CNY</small></dd></div>
        </Card>
        <p id="profit-rate" className="tw:mx-2 tw:flex tw:flex-wrap tw:items-center tw:gap-2" hidden>
          <span id="profit-rate-text" className="muted" />
          <Badge id="profit-rate-warning" variant="warning" hidden>汇率已过期</Badge>
        </p>
      </section>
    </form>
  );
}

export function PurchaseFilters({ dates }) {
  return (
    <form id="purchase-filters" className="purchase-filters" aria-label="筛选采购单">
      <EditorField id="purchase-query" label="关键词">
        <Input id="purchase-query" name="q" type="search" maxLength={120} placeholder="供应商、SKU 编码或单号" />
      </EditorField>
      <PurchaseDatePicker ref={dates.from} name="from" label="开始日期" />
      <PurchaseDatePicker ref={dates.to} name="to" label="结束日期" />
      <div className="table-actions">
        <Button variant="outline" type="submit">查询</Button>
        <Button id="clear-purchase-filters" variant="ghost" type="button">清除</Button>
      </div>
    </form>
  );
}

const purchaseEmptyClass = "tw:min-h-0 tw:items-start tw:border-t tw:px-5 tw:py-5 tw:text-start tw:max-[760px]:px-4";

export function PurchaseForm({ dateRef }) {
  return (
    <form id="purchase-form" hidden>
      <FieldSet id="purchase-fields">
        <Card as="section" className="tw:p-5 tw:max-[760px]:p-4" aria-labelledby="purchase-info-title">
          <h2 id="purchase-info-title">采购信息</h2>
          <div className="purchase-info">
            <PurchaseDatePicker ref={dateRef} name="date" label="采购日期" required />
            <EditorField id="purchase-supplier" label="供应商">
              <Input id="purchase-supplier" name="supplier" maxLength={120} required />
            </EditorField>
            <EditorField id="purchase-shipping-mark" label="唛头（选填）" className="purchase-mark">
              <NativeSelect id="purchase-shipping-mark" name="shippingMarkId" aria-describedby="purchase-mark-hint" />
              <FieldDescription id="purchase-mark-hint" className="tw:text-xs">保存后用于导出箱唛和海关清单</FieldDescription>
            </EditorField>
            <EditorField id="purchase-notes" label="备注（选填）" className="tw:col-span-full">
              <Textarea id="purchase-notes" name="notes" rows={2} maxLength={2000} className="tw:field-sizing-content tw:max-h-48" />
            </EditorField>
          </div>
        </Card>
        <Card as="section" className="purchase-lines-panel" aria-labelledby="purchase-lines-title">
          <div className="surface-bar">
            <h2 id="purchase-lines-title">
              SKU 明细<span id="purchase-line-count" className="list-count" />
            </h2>
            <Button id="add-purchase-line" variant="outline" type="button" aria-haspopup="dialog">
              <PlusIcon className="icon" aria-hidden="true" />添加 SKU
            </Button>
          </div>
          <div className="purchase-columns" aria-hidden="true">
            <span>商品 / SKU</span><span>数量（件）</span><span>装箱信息</span>
            <span>采购单价（CNY）</span><span>小计（CNY）</span><span>操作</span>
          </div>
          <div id="purchase-lines" />
          <Empty id="purchase-lines-empty" className={purchaseEmptyClass} hidden>
            <EmptyDescription>选择「添加 SKU」，可跨商品勾选采购明细</EmptyDescription>
          </Empty>
          <Empty id="purchase-catalog-empty" className={purchaseEmptyClass} hidden>
            <EmptyDescription>先在<a href="#products/new">商品档案中添加 SKU</a>，再填写采购明细</EmptyDescription>
          </Empty>
        </Card>
        <Card as="footer" className="purchase-total tw:border-0">
          <div className="purchase-summary" role="status">
            <span id="purchase-cartons">合计 0 箱</span>
            <span className="purchase-amount">采购合计 <span><strong id="purchase-total">0.00</strong> <small>CNY</small></span></span>
          </div>
          <Button id="save-purchase" type="submit" busyIndicator>保存采购单</Button>
        </Card>
      </FieldSet>
      <StatusAlert id="purchase-form-status" className="quote-status tw:mt-3" hidden />
    </form>
  );
}

const productSections = [
  ["product-info", "商品资料"],
  ["product-cover", "商品封面"],
  ["product-logistics", "默认物流"],
  ["product-skus", "SKU 信息"],
];

export function ProductForm() {
  return (
    <form id="product-form" hidden>
      <nav className="section-nav" aria-label="商品表单分区">
        {productSections.map(([id, label]) => (
          <Button key={id} type="button" variant="ghost" data-section={id}>{label}</Button>
        ))}
      </nav>
      <div className="product-form-sections">
        <Card as="section" id="product-info" className="product-form-section" aria-labelledby="product-info-title" tabIndex={-1}>
          <h2 id="product-info-title">商品资料 <span className="product-section-meta">SPU</span></h2>
          <div className="fields">
            <EditorField id="product-name" label="商品名称">
              <Input id="product-name" name="name" maxLength={120} required />
            </EditorField>
            <EditorField id="product-category" label="分类">
              <NativeSelect id="product-category" name="categoryId" className="tw:invalid:border-destructive">
                <NativeSelectOption value="0">未分类</NativeSelectOption>
              </NativeSelect>
            </EditorField>
            <EditorField id="product-description" label="商品描述" className="span-all">
              <Textarea id="product-description" name="description" rows={3} maxLength={5000} />
            </EditorField>
          </div>
        </Card>
        <Card as="section" id="product-cover" className="product-form-section" aria-labelledby="product-cover-title" tabIndex={-1}>
          <h2 id="product-cover-title">商品封面</h2>
          <div className="product-cover-content">
            <div id="cover-upload" className="tw:min-w-0" data-image-upload="商品封面" role="group"
              aria-labelledby="product-cover-title" aria-describedby="cover-upload-hint" />
            <FieldDescription id="cover-upload-hint">
              JPG、PNG、GIF 或 WebP<br />每张最多 5 MiB<br /><span id="product-upload-size">本次新图片 0 / 48 MiB</span>（含 SKU 图片）
            </FieldDescription>
          </div>
        </Card>
        <Card as="section" id="product-logistics" className="product-form-section" aria-labelledby="product-logistics-title" tabIndex={-1}>
          <header className="product-section-header">
            <h2 id="product-logistics-title">默认物流</h2>
            <FieldDescription>同一商品下的 SKU 默认使用这些参数</FieldDescription>
          </header>
          <div id="spu-logistics" />
        </Card>
        <Card as="section" id="product-skus" className="product-form-section" aria-labelledby="product-skus-title" tabIndex={-1}>
          <header className="product-section-header">
            <div className="sku-section-title">
              <h2 id="product-skus-title">SKU 信息</h2>
              <Button variant="outline" asChild><a id="open-sku-labels" hidden><TagIcon className="icon" aria-hidden="true" />生成标签</a></Button>
            </div>
            <FieldDescription id="sku-sort-help" hidden>
              拖动手柄调整顺序，也可聚焦手柄后按 <Kbd>↑</Kbd> 或 <Kbd>↓</Kbd>。
            </FieldDescription>
          </header>
          <span id="sku-sort-status" className="visually-hidden" role="status" />
          <div id="sku-editor-table" />
          <Button id="add-sku" variant="outline" type="button"><PlusIcon className="icon" aria-hidden="true" />添加 SKU</Button>
        </Card>
      </div>
      <Card as="footer" className="product-form-footer">
        <FormError id="product-error" />
        <div className="product-form-actions">
          <Button id="delete-product" variant="ghost-destructive" type="button" busyIndicator hidden>删除商品</Button>
          <div className="tw:ml-auto tw:flex tw:gap-2">
            <Button variant="outline" asChild><a id="product-cancel" href="#products">取消</a></Button>
            <Button type="submit" busyIndicator>保存商品</Button>
          </div>
        </div>
      </Card>
    </form>
  );
}
