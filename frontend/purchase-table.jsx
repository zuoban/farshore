import { useId, useLayoutEffect, useRef } from "react";
import { StatusAlert } from "./components/ui/alert.jsx";
import { Button } from "./components/ui/button.jsx";
import { Checkbox } from "./components/ui/checkbox.jsx";
import { FieldLabel } from "./components/ui/field.jsx";
import { purchaseMoney, purchaseNumber } from "./lib/format.js";
import { ListRow, ListTable } from "./list-table.jsx";

const columns = [
  { label: "单号" },
  { label: "采购日期" },
  { label: "供应商" },
  { label: "明细条数", numeric: true },
  { label: "合计（CNY）", numeric: true },
  { label: "操作", action: true },
];

function PurchaseOrderRow({ item, selected, onSelect }) {
  const checkboxId = useId();
  const { id, date, supplier, lineCount, totalCents } = item;
  const number = purchaseNumber(id);
  return (
    <ListRow columns={columns} selected={selected} heading={(
      <FieldLabel className="purchase-check tw:w-full tw:gap-3 tw:text-inherit tw:font-medium" htmlFor={checkboxId}>
        <Checkbox id={checkboxId} checked={selected} aria-label={`选择采购单 ${number}`}
          onCheckedChange={(checked) => onSelect([id], checked === true)} />
        <span className="ledger-code">{number}</span>
      </FieldLabel>
    )}
      cells={[date, supplier, lineCount, purchaseMoney(totalCents), (
        <Button asChild variant="ghost">
          <a href={`#purchase-orders/${id}`} aria-label={`查看或编辑采购单 ${number}`}>查看 / 编辑</a>
        </Button>
      )]} />
  );
}

export function PurchaseTable({ items, selection, exporting, exportError, onSelect, onClearSelection, onExport }) {
  const pageCheckbox = useRef(null);
  const exportAlert = useRef(null);
  useLayoutEffect(() => {
    if (exportError) exportAlert.current?.scrollIntoView({ block: "nearest" });
  }, [exportError]);
  if (!items.length && !selection.size) return null;
  const selectedOnPage = items.filter(({ id }) => selection.has(id)).length;
  const allChecked = selectedOnPage ? selectedOnPage === items.length || "indeterminate" : false;
  return (
    <>
      <div className="surface-bar archive-bar" data-pinned={selection.size > 0 || undefined}>
        <FieldLabel className="purchase-check" htmlFor="purchase-select-page">
          <Checkbox id="purchase-select-page" ref={pageCheckbox} disabled={!items.length} checked={allChecked}
            onCheckedChange={(checked) => onSelect(items.map(({ id }) => id), checked === true)} />全选本页
        </FieldLabel>
        <div className="table-actions">
          {selection.size > 0 && (
            <Button type="button" variant="ghost" onClick={() => {
              if (items.length) pageCheckbox.current?.focus();
              onClearSelection();
            }}>清除选择</Button>
          )}
          <Button id="export-purchase-customs-batch" type="button" variant="outline" busyIndicator busyLabel="正在导出…"
            disabled={!selection.size || exporting}
            aria-describedby={exportError ? "purchase-export-error" : undefined}
            aria-busy={exporting || undefined} onClick={onExport}>
            {selection.size ? `导出所选海关清单（${selection.size}）` : "导出所选海关清单"}
          </Button>
        </div>
      </div>
      {exportError && (
        <StatusAlert id="purchase-export-error" ref={exportAlert} role="alert" variant="destructive"
          className="tw:mx-4 tw:my-3 tw:w-auto tw:scroll-mb-3">
          {exportError}
        </StatusAlert>
      )}
      {items.length > 0 && (
        <ListTable columns={columns} bodyId="purchase-rows" aria-label="采购单列表">
          {items.map((item) => (
            <PurchaseOrderRow key={item.id} item={item} selected={selection.has(item.id)} onSelect={onSelect} />
          ))}
        </ListTable>
      )}
    </>
  );
}
