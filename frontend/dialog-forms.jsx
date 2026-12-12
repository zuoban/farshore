import { XIcon } from "lucide-react";
import { flushSync } from "react-dom";
import { createRoot } from "react-dom/client";
import { Button } from "./components/ui/button.jsx";
import { DialogHeader } from "./components/ui/dialog.jsx";
import { FieldDescription, FieldLegend, FieldSet } from "./components/ui/field.jsx";
import { Input } from "./components/ui/input.jsx";
import { NativeSelect, NativeSelectOption } from "./components/ui/native-select.jsx";
import { Textarea } from "./components/ui/textarea.jsx";
import { EditorField, FormError, NumberField } from "./editor-fields.jsx";
import { FormDialogFooter } from "./form-dialogs.jsx";

function FormHeader({ dialogId, titleId, title, children }) {
  return (
    <DialogHeader className="dialog-header tw:flex-row tw:text-start">
      <div className="tw:min-w-0">
        <h2 id={titleId}>{title}</h2>
        {children}
      </div>
      <Button className="close-button" variant="ghost" type="button" data-close={dialogId} aria-label="关闭">
        <XIcon aria-hidden="true" />
      </Button>
    </DialogHeader>
  );
}

function ProductImportForm(dialog) {
  return (
    <form id="product-import-form" className="dialog-form">
      <FormHeader {...dialog}><p id="product-import-filename" className="muted tw:wrap-anywhere" /></FormHeader>
      <div className="dialog-body">
        <FieldSet>
          <FieldLegend id="import-conflict-label" className="tw:mb-0 tw:text-sm">同一分类下已有同名商品时</FieldLegend>
          <div id="import-conflict-options" />
        </FieldSet>
        <FieldDescription className="tw:mt-3">此选择适用于整个商品包，其他商品照常新增。</FieldDescription>
      </div>
      <FormDialogFooter dialogId={dialog.dialogId}><Button type="submit">确认导入</Button></FormDialogFooter>
    </form>
  );
}

function PurchaseSkuDialog(dialog) {
  return (
    <div className="dialog-form">
      <FormHeader {...dialog} />
      <div id="purchase-sku-picker" className="tw:contents" />
    </div>
  );
}

function ShippingMarkForm(dialog) {
  return (
    <form id="shipping-mark-form" className="dialog-form">
      <FormHeader {...dialog} />
      <div className="dialog-body tw:grid tw:gap-3">
        <section id="shipping-mark-conflict" className="tw:min-w-0 tw:rounded-md tw:bg-raised tw:p-3 tw:text-sm"
          aria-labelledby="shipping-mark-latest-title" aria-describedby="shipping-mark-conflict-hint" tabIndex={-1} hidden>
          <div className="tw:flex tw:items-center tw:justify-between tw:gap-2">
            <h3 id="shipping-mark-latest-title" className="tw:font-semibold">最新版本</h3>
            <Button id="load-latest-shipping-mark" variant="outline" size="sm" type="button">载入最新内容</Button>
          </div>
          <div className="tw:my-2 tw:max-h-32 tw:overflow-auto tw:wrap-anywhere" tabIndex={0}>
            <p id="shipping-mark-latest-name" className="tw:font-medium" />
            <p id="shipping-mark-latest-text" className="tw:whitespace-pre-wrap" />
          </div>
          <FieldDescription id="shipping-mark-conflict-hint" role="status">下方保留了你的输入，请核对最新版本后再操作。</FieldDescription>
        </section>
        <EditorField id="shipping-mark-name" label="唛头名称">
          <Input id="shipping-mark-name" name="name" maxLength={80} placeholder="例如：菲律宾唛头" required />
        </EditorField>
        <EditorField id="shipping-mark-text" label="唛头文本">
          <Textarea id="shipping-mark-text" name="text" rows={6} spellCheck={false} aria-describedby="shipping-mark-hint" />
          <FieldDescription id="shipping-mark-hint">按外箱排版填写，换行和空格会保留。</FieldDescription>
        </EditorField>
      </div>
      <FormError id="shipping-mark-error" className="dialog-error" />
      <FormDialogFooter dialogId={dialog.dialogId}
        secondaryAction={<Button id="delete-shipping-mark" variant="ghost-destructive" type="button" busyIndicator hidden>删除唛头</Button>}>
        <Button id="save-shipping-mark" type="submit" busyIndicator>保存唛头</Button>
      </FormDialogFooter>
    </form>
  );
}

function CategoryForm(dialog) {
  return (
    <form id="category-form" className="dialog-form">
      <FormHeader {...dialog} />
      <div className="dialog-body">
        <EditorField id="category-name" label="分类名称">
          <Input id="category-name" name="name" maxLength={80} required />
        </EditorField>
        <FieldDescription id="category-in-use" className="tw:mt-3" hidden>请先为关联商品更换或清除分类，再删除此分类。</FieldDescription>
      </div>
      <FormError id="category-error" className="dialog-error" />
      <FormDialogFooter dialogId={dialog.dialogId}
        secondaryAction={<Button id="delete-category" variant="ghost-destructive" type="button" busyIndicator hidden>删除分类</Button>}>
        <Button type="submit" busyIndicator>保存分类</Button>
      </FormDialogFooter>
    </form>
  );
}

function MarketForm(dialog) {
  return (
    <form id="market-form" className="dialog-form">
      <FormHeader {...dialog} />
      <div className="dialog-body">
        <div className="fields">
          <EditorField id="market-name" label="市场名称">
            <Input id="market-name" name="name" maxLength={80} placeholder="如美国" required />
          </EditorField>
          <EditorField id="market-platform" label="平台名称">
            <Input id="market-platform" name="platform" maxLength={80} placeholder="如 Amazon" required />
          </EditorField>
          <EditorField id="market-currency" label="币种">
            <NativeSelect id="market-currency" name="currency" required />
          </EditorField>
          <EditorField id="market-decimals" label="金额小数位">
            <NativeSelect id="market-decimals" name="decimals">
              {[0, 1, 2, 3].map((value) => <NativeSelectOption key={value} value={value}>{value}</NativeSelectOption>)}
            </NativeSelect>
          </EditorField>
          <NumberField id="market-freight" label="海运费（CNY/m³）" name="freightRate" max={100000000} required />
          <NumberField id="market-fee" label="平台费率（折后售价 %）" name="feePercent" max={99.99} required />
          <NumberField id="market-fixed-fee" label="单件固定成本（CNY）" name="fixedFee" max={10000000000000000} required />
          <NumberField id="market-margin" label="目标利润率（折后售价 %）" name="margin" max={99.99} required />
          <div>
            <NumberField id="market-discount" label="平台折扣（%）" name="discountPercent" max={99.99}
              required aria-describedby="market-discount-help" />
            <FieldDescription id="market-discount-help" className="tw:mt-1">填 10 表示打九折，填 0 表示原价销售</FieldDescription>
          </div>
        </div>
        <FieldDescription className="tw:mt-3">固定成本可包含尾程运费、固定交易费等按件支出</FieldDescription>
      </div>
      <FormError id="market-error" className="dialog-error" />
      <FormDialogFooter dialogId={dialog.dialogId}
        secondaryAction={<Button id="delete-market" variant="ghost-destructive" type="button" busyIndicator hidden>删除配置</Button>}>
        <Button type="submit" busyIndicator>保存配置</Button>
      </FormDialogFooter>
    </form>
  );
}

function RateForm(dialog) {
  return (
    <form id="rate-form" className="dialog-form">
      <FormHeader {...dialog} />
      <div className="dialog-body">
        <div className="fields">
          <EditorField id="rate-currency" label="币种代码">
            <Input id="rate-currency" name="currency" maxLength={3} pattern="[A-Za-z]{3}" placeholder="如 USD" required />
          </EditorField>
          <NumberField id="rate-manual" label="手填汇率（CNY）" name="manualRate" min={0.00000001} max={100000000}
            aria-describedby="rate-help" />
        </div>
        <div id="rate-auto-sync" />
        <FieldDescription id="rate-help" className="tw:mt-3">按 1 单位该币种折合多少 CNY 填写。开启自动同步时，手填值仅在该币种尚未成功同步时使用。关闭自动同步时使用手填值。</FieldDescription>
      </div>
      <FormError id="rate-error" className="dialog-error" />
      <FormDialogFooter dialogId={dialog.dialogId}><Button type="submit" busyIndicator>保存汇率</Button></FormDialogFooter>
    </form>
  );
}

const forms = [
  ["product-import-dialog", "product-import-title", "导入商品包", ProductImportForm],
  ["purchase-sku-dialog", "purchase-sku-title", "批量添加 SKU", PurchaseSkuDialog],
  ["shipping-mark-dialog", "shipping-mark-dialog-title", "添加唛头", ShippingMarkForm],
  ["category-dialog", "category-dialog-title", "添加分类", CategoryForm],
  ["market-dialog", "market-dialog-title", "添加市场平台", MarketForm],
  ["rate-dialog", "rate-dialog-title", "添加币种", RateForm],
];

export function mountDialogForms(container) {
  flushSync(() => {
    for (const [dialogId, titleId, title, Form] of forms) {
      const element = document.createElement("div");
      element.id = dialogId;
      element.hidden = true;
      element.setAttribute("aria-labelledby", titleId);
      container.append(element);
      createRoot(element).render(<Form dialogId={dialogId} titleId={titleId} title={title} />);
    }
  });
}
