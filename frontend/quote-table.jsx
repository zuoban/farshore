import { ArrowRightIcon } from "lucide-react";
import { Badge } from "./components/ui/badge.jsx";
import { Button } from "./components/ui/button.jsx";
import { TableCell } from "./components/ui/table.jsx";
import { moneyFormats, numbers, quoteRateSources, rateDates } from "./lib/format.js";
import { ListRow, ListTable } from "./list-table.jsx";

const columns = [
  { label: "市场 / 平台" },
  { label: "建议标价", numeric: true, headClassName: "price-heading" },
  { label: "折后售价", numeric: true },
  { label: "单件海运费", numeric: true },
  { label: "单件成本", numeric: true },
  { label: "平台费用", numeric: true },
  { label: "预计利润", numeric: true },
  { label: "折后利润率", numeric: true },
];

function QuoteRow({ quote, productId }) {
  const { market, amounts, rateInfo } = quote;
  const { currency, exchangeRate } = market;
  const heading = (
    <>
      <strong>{market.name}</strong>
      <span className="muted">{market.platform}</span>
      {exchangeRate !== null && (
        <span className="muted">1 {currency} = {numbers.format(exchangeRate)} CNY · {quoteRateSources[rateInfo.source]}</span>
      )}
      {rateInfo.source === "coinbase" && Boolean(rateInfo.syncedAt) && (
        <time className="muted" dateTime={new Date(rateInfo.syncedAt).toISOString()}>最近成功同步 {rateDates.format(rateInfo.syncedAt)}</time>
      )}
      {rateInfo.stale && <Badge variant="warning">汇率已过期</Badge>}
    </>
  );
  if (!amounts) {
    return (
      <ListRow columns={columns} heading={heading}>
        <TableCell role="cell" colSpan={columns.length - 1} className="quote-setup">
          {quote.packingPending && (
            <Button asChild variant="ghost" size="sm">
              <a href={`#products/${productId}/edit`}>设置装箱数<ArrowRightIcon className="icon" aria-hidden="true" /></a>
            </Button>
          )}
          {market.freightRate === null && (
            <Button type="button" variant="ghost" size="sm" data-action="edit-market" data-id={market.id}>
              配置海运费<ArrowRightIcon className="icon" aria-hidden="true" />
            </Button>
          )}
          {exchangeRate === null && (
            <Button asChild variant="ghost">
              <a href="#rates">维护 {currency} 汇率<ArrowRightIcon className="icon" aria-hidden="true" /></a>
            </Button>
          )}
          {market.fixedFeePending && <span className="muted">固定成本待汇率折算</span>}
        </TableCell>
      </ListRow>
    );
  }
  const { display } = amounts;
  const marketMoney = moneyFormats[market.decimals];
  const cny = (value) => `${moneyFormats[2].format(value)} CNY`;
  return (
    <ListRow columns={columns} heading={heading} cells={[
      <strong className="price-value">{marketMoney.format(display.price)} <small>{currency}</small></strong>,
      `${marketMoney.format(display.discountedPrice)} ${currency}`,
      `${numbers.format(display.freightCny)} CNY`,
      cny(display.totalCny),
      cny(display.platformFeeCny),
      cny(display.profitCny),
      `${moneyFormats[2].format(display.actualMargin)}%`,
    ]} />
  );
}

export function QuoteTable({ quotes, productId }) {
  return (
    <ListTable columns={columns} bodyId="quote-rows" aria-labelledby="quote-list-title">
      {quotes.map((quote) => <QuoteRow key={quote.market.id} quote={quote} productId={productId} />)}
    </ListTable>
  );
}
