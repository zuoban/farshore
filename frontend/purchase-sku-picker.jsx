import { SearchIcon } from "lucide-react";
import { useId, useState } from "react";
import { Badge } from "./components/ui/badge.jsx";
import { Button } from "./components/ui/button.jsx";
import { Checkbox } from "./components/ui/checkbox.jsx";
import { Empty, EmptyDescription } from "./components/ui/empty.jsx";
import { FieldLabel, FieldLegend, FieldSet } from "./components/ui/field.jsx";
import { InputGroup, InputGroupAddon, InputGroupInput } from "./components/ui/input-group.jsx";
import { FormDialogFooter } from "./form-dialogs.jsx";

function PurchaseOption({ option, checked, onCheckedChange }) {
  const id = useId();
  const { sku, disabled } = option;
  return (
    <FieldLabel className="purchase-check tw:w-full" htmlFor={id}>
      <Checkbox id={id} disabled={disabled} checked={disabled || checked} onCheckedChange={onCheckedChange} />
      <span><span className="ledger-code">{sku.code}</span>{sku.name !== sku.code && ` · ${sku.name}`}</span>
      {disabled && <small>已在单中</small>}
    </FieldLabel>
  );
}

export function PurchaseSkuPicker({ groups, capacity, onConfirm }) {
  const [search, setSearch] = useState("");
  const [selection, setSelection] = useState(() => new Set());
  const query = search.trim().toLowerCase();
  const visible = groups.map(({ product, options }) => ({
    product,
    options: product.name.toLowerCase().includes(query) ? options : options.filter(({ sku, disabled }) =>
      `${sku.code}${sku.name !== sku.code ? ` · ${sku.name}` : ""}${disabled ? "已在单中" : ""}`.toLowerCase().includes(query)),
  })).filter(({ options }) => options.length > 0);
  const selected = groups.flatMap(({ options }) => options.filter(({ key, disabled }) => !disabled && selection.has(key)));
  const eligible = visible.flatMap(({ options }) => options.filter(({ disabled }) => !disabled));
  const visibleChecked = eligible.filter(({ key }) => selection.has(key)).length;
  const allChecked = visibleChecked ? visibleChecked === eligible.length || "indeterminate" : false;
  const count = selected.length;
  const overCapacity = count > capacity;

  function select(options, checked) {
    setSelection((previous) => {
      const next = new Set(previous);
      for (const { key } of options) {
        if (checked) next.add(key);
        else next.delete(key);
      }
      return next;
    });
  }

  return (
    <>
      <div className="purchase-picker-tools">
        <InputGroup className="tw:flex-[1_1_220px]">
          <InputGroupAddon className="tw:pl-3 tw:pr-0" aria-hidden="true">
            <SearchIcon className="icon" />
          </InputGroupAddon>
          <InputGroupInput id="purchase-sku-search" type="search" aria-label="搜索商品或 SKU" placeholder="搜索商品名称、SKU 编码或名称"
            value={search} onChange={(event) => setSearch(event.target.value)} />
        </InputGroup>
        <FieldLabel className="purchase-check" htmlFor="purchase-sku-all">
          <Checkbox id="purchase-sku-all" disabled={!eligible.length} checked={allChecked}
            onCheckedChange={(checked) => select(eligible, checked)} />全选当前结果
        </FieldLabel>
      </div>
      <div className="dialog-body purchase-picker-body">
        <div id="purchase-sku-options">
          {visible.map(({ product, options }) => (
            <FieldSet key={product.id} className="tw:gap-0">
              <FieldLegend className="tw:text-[15px] tw:font-semibold">{product.name}</FieldLegend>
              {options.map((option) => (
                <PurchaseOption key={option.key} option={option} checked={selection.has(option.key)}
                  onCheckedChange={(checked) => select([option], checked)} />
              ))}
            </FieldSet>
          ))}
        </div>
        {!visible.length && (
          <Empty id="purchase-sku-no-results" className="tw:min-h-0 tw:p-4" role="status">
            <EmptyDescription>没有匹配的 SKU，试试其他名称或编码</EmptyDescription>
          </Empty>
        )}
      </div>
      <FormDialogFooter dialogId="purchase-sku-dialog" secondaryAction={
        <Badge id="purchase-sku-count" variant={overCapacity ? "destructive" : "secondary"}
          className="tw:min-w-0 tw:shrink tw:whitespace-normal tw:wrap-anywhere" role="status">
          {overCapacity ? `超出 ${count - capacity} 项，请减少勾选` : `待添加 ${count} 项，最多可添加 ${capacity} 项`}
        </Badge>
      }>
        <Button id="confirm-purchase-skus" type="button" disabled={!count || overCapacity} onClick={() => onConfirm(selected)}>加入明细</Button>
      </FormDialogFooter>
    </>
  );
}
