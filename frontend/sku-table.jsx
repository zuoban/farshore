import { useId, useImperativeHandle, useState } from "react";
import { ChevronDownIcon, GripVerticalIcon } from "lucide-react";
import { Button } from "./components/ui/button.jsx";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "./components/ui/collapsible.jsx";
import { Field, FieldDescription, FieldLabel } from "./components/ui/field.jsx";
import { Input } from "./components/ui/input.jsx";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "./components/ui/table.jsx";
import { LogisticsFields } from "./editor-fields.jsx";

function SKUField({ label, ...props }) {
  return (
    <TableCell role="cell">
      <Field as="label" className="tw:gap-0">
        <FieldLabel as="span" className="sku-field-label">{label}</FieldLabel>
        <Input aria-label={label} {...props} />
      </Field>
    </TableCell>
  );
}

function SKURow({ row, position, sortable }) {
  const id = useId();
  const [open, setOpen] = useState(false);
  useImperativeHandle(row.disclosure, () => ({ setOpen }), []);
  return (
    <Collapsible asChild open={open} onOpenChange={setOpen}>
      <TableBody className="sku-block" role="rowgroup" ref={row.element}>
        <TableRow className="sku-entry" role="row">
          <TableCell className="sku-sort-cell" role="cell" hidden={!sortable}>
            <Button
              className="sku-sort-handle"
              type="button"
              variant="outline"
              aria-describedby="sku-sort-help"
              aria-keyshortcuts="ArrowUp ArrowDown"
              aria-label={`调整第 ${position} 个 SKU 的顺序`}
            >
              <GripVerticalIcon aria-hidden="true" />
            </Button>
          </TableCell>
          <SKUField label="SKU 编码" data-sku="code" maxLength={80} required />
          <SKUField label="SKU 名称" data-sku="name" maxLength={120} required />
          <SKUField
            label="采购成本（CNY/件）"
            aria-label="单件采购成本（CNY）"
            data-sku="cost"
            type="number"
            inputMode="decimal"
            step="any"
            min="0"
            max="100000000"
            required
          />
          <SKUField label="备注" data-sku="notes" type="text" maxLength={1000} />
          <TableCell role="cell">
            <span className="sku-field-label" aria-hidden="true">图片</span>
            <div data-image-upload="SKU 图片" />
          </TableCell>
          <TableCell role="cell">
            <div className="sku-actions">
              <CollapsibleTrigger asChild aria-controls={id}>
                <Button type="button" size="sm" variant="ghost" aria-label={`SKU ${position} 物流覆盖`}>
                  物流覆盖<ChevronDownIcon className="icon" aria-hidden="true" />
                </Button>
              </CollapsibleTrigger>
              <Button
                type="button"
                variant="ghost-destructive"
                size="sm"
                data-remove-sku
                aria-label={`移除 SKU ${position}`}
                hidden={!sortable}
              >
                移除
              </Button>
            </div>
          </TableCell>
        </TableRow>
        <CollapsibleContent asChild id={id} forceMount>
          <TableRow className="sku-overrides" role="row" hidden={!open}>
            <TableCell role="cell" colSpan={sortable ? 7 : 6}>
              <FieldDescription className="tw:mb-3">留空使用默认值，覆盖尺寸时须填写长、宽、高</FieldDescription>
              <div data-sku-logistics><LogisticsFields /></div>
            </TableCell>
          </TableRow>
        </CollapsibleContent>
      </TableBody>
    </Collapsible>
  );
}

export function SKUTable({ rows }) {
  const sortable = rows.length > 1;
  return (
    <Table id="sku-table" role="table" aria-labelledby="product-skus-title" containerProps={{ className: "tw:overflow-visible" }}>
      <TableHeader role="rowgroup" className="tw:[&_tr]:border-0">
        <TableRow role="row">
          <TableHead className="sku-sort-cell" role="columnheader" scope="col" hidden={!sortable}>排序</TableHead>
          <TableHead role="columnheader" scope="col">SKU 编码</TableHead>
          <TableHead role="columnheader" scope="col">SKU 名称</TableHead>
          <TableHead role="columnheader" scope="col">采购成本 <span className="product-section-meta">CNY/件</span></TableHead>
          <TableHead role="columnheader" scope="col">备注</TableHead>
          <TableHead role="columnheader" scope="col">图片</TableHead>
          <TableHead role="columnheader" scope="col">操作</TableHead>
        </TableRow>
      </TableHeader>
      {rows.map((row, index) => <SKURow key={row.id} row={row} position={index + 1} sortable={sortable} />)}
    </Table>
  );
}
