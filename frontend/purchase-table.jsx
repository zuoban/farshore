import { Button } from "./components/ui/button.jsx";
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

export function PurchaseTable({ items }) {
  return (
    <ListTable columns={columns} bodyId="purchase-rows" aria-label="采购单列表">
      {items.map(({ id, date, supplier, lineCount, totalCents }) => {
        const number = purchaseNumber(id);
        return (
          <ListRow key={id} columns={columns} heading={<span className="ledger-code">{number}</span>}
            cells={[date, supplier, lineCount, purchaseMoney(totalCents), (
              <Button asChild variant="ghost">
                <a href={`#purchase-orders/${id}`} aria-label={`查看或编辑采购单 ${number}`}>查看 / 编辑</a>
              </Button>
            )]} />
        );
      })}
    </ListTable>
  );
}
