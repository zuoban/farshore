import { Button } from "./components/ui/button.jsx";
import { FieldDescription } from "./components/ui/field.jsx";
import { NumberField } from "./editor-fields.jsx";

function LineCatalogFields() {
  return (
    <>
      <div className="tw:min-w-0" data-catalog-field><select name="productId" required hidden /></div>
      <div className="tw:min-w-0" data-catalog-field><select name="skuCode" required hidden /></div>
    </>
  );
}

function QuantityField({ label, quantity = 1 }) {
  return <NumberField label={label} name="quantity" inputMode="numeric" min={1} max={1000000} step={1} defaultValue={quantity} required />;
}

export function ProfitLineContents() {
  return (
    <>
      <LineCatalogFields />
      <QuantityField label="销售数量" />
      <dl className="profit-line-costs">
        <div><dt>单件成本</dt><dd data-profit-unit>—</dd></div>
        <div><dt>小计</dt><dd data-profit-subtotal>—</dd></div>
      </dl>
      <Button type="button" variant="ghost-destructive" data-remove-profit-line>移除</Button>
    </>
  );
}

export function PurchaseLineContents({ number, productName, skuCode, skuName, quantity, unitPrice10000 }) {
  return (
    <>
      {number ? (
        <div className="purchase-snapshot">
          <strong data-purchase-product>{productName}</strong>
          <span className="muted"><span className="ledger-code">{skuCode}</span>{skuName !== skuCode && ` · ${skuName}`}</span>
        </div>
      ) : (
        <div className="purchase-catalog"><LineCatalogFields /></div>
      )}
      <div className="purchase-quantity">
        <QuantityField label="数量（件）" quantity={quantity} />
        <FieldDescription as="small" className="tw:text-xs" data-purchase-cartons />
      </div>
      <NumberField label="采购单价（CNY）" name="unitPrice" max={100000000} step={0.0001}
        defaultValue={unitPrice10000 === undefined ? "" : unitPrice10000 / 10000} required />
      <div className="purchase-subtotal"><span>小计（CNY）</span><strong data-purchase-subtotal>—</strong></div>
      <Button type="button" variant="ghost" data-remove-purchase>移除</Button>
    </>
  );
}
