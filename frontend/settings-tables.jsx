import { Badge } from "./components/ui/badge.jsx";
import { Button } from "./components/ui/button.jsx";
import { numbers, rateDates } from "./lib/format.js";
import { ListRow, ListTable } from "./list-table.jsx";

const shippingMarkColumns = [
  { label: "唛头名称" },
  { label: "文本预览", cellClassName: "span-all" },
  { label: "操作", action: true },
];

export function ShippingMarkTable({ items }) {
  return (
    <ListTable columns={shippingMarkColumns} bodyId="shipping-mark-rows" aria-labelledby="shipping-mark-list-title">
      {items.map(({ id, name, text }) => (
        <ListRow key={id} columns={shippingMarkColumns} heading={<strong>{name}</strong>} cells={[
          <span className="tw:line-clamp-3 tw:font-mono tw:whitespace-pre-wrap tw:wrap-anywhere">{text || "—"}</span>,
          <Button type="button" variant="ghost" size="sm"
            data-action="edit-shipping-mark" data-id={id} aria-label={`编辑唛头 ${name}`}>编辑</Button>,
        ]} />
      ))}
    </ListTable>
  );
}

const marketColumns = [
  { label: "市场 / 平台" },
  { label: "币种" },
  { label: "海运费（CNY/m³）", numeric: true },
  { label: "平台费率", numeric: true },
  { label: "平台折扣", numeric: true },
  { label: "固定成本（CNY）", numeric: true },
  { label: "目标利润率", numeric: true },
  { label: "操作", action: true },
];

export function MarketTable({ markets }) {
  return (
    <ListTable columns={marketColumns} bodyId="market-rows" aria-labelledby="market-list-title">
      {markets.map((profile) => (
        <ListRow key={profile.id} columns={marketColumns}
          heading={<><strong>{profile.name}</strong><span className="muted">{profile.platform}</span></>}
          cells={[
            <span className="currency-code">{profile.currency}</span>,
            profile.freightRate === null ? "待配置" : numbers.format(profile.freightRate),
            `${numbers.format(profile.feePercent)}%`,
            `${numbers.format(profile.discountPercent)}%`,
            profile.fixedFeePending ? "待汇率换算" : `${numbers.format(profile.fixedFee)} CNY`,
            `${numbers.format(profile.margin)}%`,
            <Button type="button" variant="ghost" size="sm"
              data-action="edit-market" data-id={profile.id} aria-label={`编辑 ${profile.name} / ${profile.platform}`}>编辑</Button>,
          ]} />
      ))}
    </ListTable>
  );
}

const rateColumns = [
  { label: "币种" },
  { label: "生效汇率（CNY）", numeric: true },
  { label: "手填汇率（CNY）", numeric: true },
  { label: "同步状态" },
  { label: "最近成功同步" },
  { label: "操作", action: true },
];

function RateRow({ rate }) {
  const { currency, autoSync, manualRate, syncedRate, attemptedAt, syncedAt } = rate;
  const fixed = currency === "CNY";
  const effective = autoSync ? syncedRate ?? manualRate : manualRate;
  let status = fixed ? "固定汇率" : "手动维护";
  let statusClass;
  if (autoSync) {
    const failed = attemptedAt > syncedAt;
    status = failed ? "最近同步未更新" : syncedAt ? "自动同步" : "等待首次同步";
    statusClass = failed ? "tw:bg-danger-soft tw:text-danger"
      : syncedAt ? "tw:bg-success-soft tw:text-success" : "tw:bg-accent-soft tw:text-accent";
  }
  return (
    <ListRow columns={rateColumns} heading={<span className="currency-code">{currency}</span>} cells={[
      effective === null ? "待同步" : (
        <>
          <strong className="rate-value">{numbers.format(effective)}</strong>
          {autoSync && <span className="muted">{syncedRate === null ? "手填备用" : "Coinbase"}</span>}
        </>
      ),
      fixed || manualRate === null ? "—" : numbers.format(manualRate),
      <Badge variant={fixed && !autoSync ? "outline" : "secondary"} className={statusClass}>{status}</Badge>,
      syncedAt ? <time dateTime={new Date(syncedAt).toISOString()}>{rateDates.format(syncedAt)}</time> : "—",
      fixed ? "—" : (
        <Button type="button" variant="ghost" size="sm"
          data-action="edit-rate" data-id={currency} aria-label={`编辑 ${currency} 汇率`}>编辑</Button>
      ),
    ]} />
  );
}

export function RateTable({ rates }) {
  return (
    <ListTable columns={rateColumns} bodyId="rate-rows" aria-labelledby="rate-list-title">
      {rates.map((rate) => <RateRow key={rate.currency} rate={rate} />)}
    </ListTable>
  );
}
