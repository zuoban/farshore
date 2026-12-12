import { ArrowRightIcon, PackageIcon, SearchIcon } from "lucide-react";
import React, { useId, useLayoutEffect, useRef, useState } from "react";
import { StatusAlert } from "./components/ui/alert.jsx";
import { Button } from "./components/ui/button.jsx";
import { Card } from "./components/ui/card.jsx";
import { Checkbox } from "./components/ui/checkbox.jsx";
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "./components/ui/empty.jsx";
import { FieldLabel } from "./components/ui/field.jsx";
import { InputGroup, InputGroupAddon, InputGroupInput } from "./components/ui/input-group.jsx";
import { NativeSelect, NativeSelectOption } from "./components/ui/native-select.jsx";
import { Pagination } from "./components/ui/pagination.jsx";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "./components/ui/table.jsx";

const pageSize = 50;
const numbers = new Intl.NumberFormat("zh-CN");
const dates = new Intl.DateTimeFormat("zh-CN", { dateStyle: "medium" });

function catalogEntries(products, categories, query) {
  const names = new Map(categories.map(({ id, name }) => [id, name]));
  const terms = query ? query.split(/\s+/) : [];
  const entries = [];
  for (const product of products) {
    const category = names.get(product.categoryId) ?? product.category ?? "";
    const name = product.name.toLowerCase();
    const categoryKey = category.toLowerCase();
    const remaining = terms.filter((term) => !name.includes(term) && !categoryKey.includes(term));
    const exactCode = query && product.skus.some((sku) => sku.code.toLowerCase() === query);
    if (!remaining.length && !exactCode) {
      entries.push({ product, category });
      continue;
    }
    const required = remaining.length ? remaining : terms;
    const matches = [];
    product.skus.forEach((sku, index) => {
      const code = sku.code.toLowerCase();
      const variant = sku.name.toLowerCase();
      if (required.every((term) => code.includes(term) || variant.includes(term))) matches.push(index);
    });
    if (matches.length) entries.push({ product, category, matches });
  }
  return entries;
}

function Metric({ label, value }) {
  return (
    <div>
      <dt>{label}</dt>
      <dd>{numbers.format(value)}</dd>
    </div>
  );
}

function LabeledCell({ label, numeric, children }) {
  return (
    <TableCell role="cell" className={numeric ? "numeric" : undefined}>
      <span className="table-label" aria-hidden="true">{label}</span>
      {children}
    </TableCell>
  );
}

export function skuOptionText({ code, name }) {
  return name === code ? code : `${code} · ${name}`;
}

export function quoteChoices({ skus, revision }, indices) {
  // Count across the saved product, even when a search narrows the results to one SKU.
  const counts = new Map();
  for (const { code } of skus) counts.set(code, (counts.get(code) ?? 0) + 1);
  function choice(index) {
    const sku = skus[index];
    const params = new URLSearchParams({ sku: sku.code });
    const repeated = counts.get(sku.code) > 1;
    if (repeated) {
      params.set("skuNumber", index + 1);
      params.set("revision", revision);
    }
    const prefix = repeated ? `${index + 1}. ` : "";
    return { sku, prefix, title: prefix + skuOptionText(sku), query: params.toString() };
  }
  return indices ? indices.map(choice) : skus.map((_, index) => choice(index));
}

function SKUChoice({ product, choices, choice, onPick }) {
  if (!choices) return numbers.format(product.skus.length);
  return (
    <div className="catalog-match">
      <small>匹配 SKU · {choices.length} / {product.skus.length}</small>
      {choices.length === 1 ? (
        <span>
          <span className="ledger-code">{choice.prefix}{choice.sku.code}</span>
          {choice.sku.name !== choice.sku.code && ` · ${choice.sku.name}`}
        </span>
      ) : (
        <NativeSelect aria-label={`${product.name}：选择要定价的 SKU`} value={choice?.query ?? ""} onChange={(event) => onPick(event.target.value)}>
          <NativeSelectOption value="" disabled>选择要定价的 SKU</NativeSelectOption>
          {choices.map(({ query, title }) => (
            <NativeSelectOption key={query} value={query}>{title}</NativeSelectOption>
          ))}
        </NativeSelect>
      )}
    </div>
  );
}

function selectedQuoteChoice(choices, picked, query) {
  if (choices.length === 1) return choices[0];
  if (picked) return choices.find((item) => item.query === picked);
  let exact;
  for (const choice of choices) {
    if (choice.sku.code.toLowerCase() !== query) continue;
    if (exact) return;
    exact = choice;
  }
  return exact;
}

function ProductRow({ entry, query, imageURL, selected, onSelect, onCopy, onQuote }) {
  const { product, category, matches } = entry;
  const checkboxId = useId();
  const [picked, setPicked] = useState("");
  const choices = matches && quoteChoices(product, matches);
  const choice = choices && selectedQuoteChoice(choices, picked, query);
  const canQuote = !choices || Boolean(choice);
  return (
    <TableRow role="row" data-state={selected ? "selected" : undefined}>
      <TableHead role="rowheader" scope="row" className="row-heading">
        <FieldLabel className="product-name product-check tw:w-full" htmlFor={checkboxId}>
          <Checkbox id={checkboxId} checked={selected} aria-label={`选择 ${product.name}`}
            onCheckedChange={(checked) => onSelect([product.id], checked)} />
          {product.coverId ? (
            <img className="thumbnail" src={imageURL(product.coverId)} alt="" loading="lazy" />
          ) : (
            <span className="thumbnail"><PackageIcon className="icon" aria-hidden="true" /></span>
          )}
          <strong>{product.name}</strong>
        </FieldLabel>
      </TableHead>
      <LabeledCell label="分类">
        <span className="tw:text-body tw:wrap-anywhere">{category || "未分类"}</span>
      </LabeledCell>
      <LabeledCell label="SKU" numeric><SKUChoice product={product} choices={choices} choice={choice} onPick={setPicked} /></LabeledCell>
      <LabeledCell label="最近更新">
        <time dateTime={new Date(product.updatedAt).toISOString()}>{dates.format(product.updatedAt)}</time>
      </LabeledCell>
      <TableCell role="cell" className="row-actions">
        <Button asChild size="sm" variant="ghost"><a href={`#products/${product.id}/edit`} aria-label={`编辑 ${product.name}`}>编辑</a></Button>
        <Button type="button" size="sm" variant="ghost" busyIndicator aria-label={`复制 ${product.name}`}
          onClick={(event) => onCopy(product.id, event.currentTarget)}>复制</Button>
        <Button type="button" size="sm" variant="ghost" className="catalog-quote" disabled={!canQuote}
          aria-label={canQuote ? `查看 ${product.name}${choice ? ` ${choice.title}` : ""} 的定价` : `请先选择 ${product.name} 要定价的 SKU`}
          onClick={() => onQuote(product.id, choice?.query ?? "")}>定价</Button>
      </TableCell>
    </TableRow>
  );
}

function CatalogEmpty({ query, clearSearch }) {
  return (
    <Empty className="catalog-empty">
      <EmptyHeader>
        <EmptyMedia variant="icon">{query ? <SearchIcon className="icon" /> : <PackageIcon className="icon" />}</EmptyMedia>
        <EmptyTitle>{query ? "没有匹配的商品" : "还没有商品"}</EmptyTitle>
        <EmptyDescription>{query ? "试试减少关键词，或换个商品名称、分类或 SKU 编码" : "建立商品档案后，即可录入 SKU 成本、管理箱规和计算报价"}</EmptyDescription>
      </EmptyHeader>
      <EmptyContent className="tw:mt-2">
        {query ? (
          <Button type="button" variant="outline" onClick={clearSearch}>清除搜索</Button>
        ) : (
          <Button asChild variant="outline"><a href="#products/new">添加第一个商品<ArrowRightIcon className="icon" aria-hidden="true" /></a></Button>
        )}
      </EmptyContent>
    </Empty>
  );
}

export function Catalog({ products, categories, imageURL, marketCount, selection, archiveAction, exportError, onSelect, onClearSelection, onExport, onCopy, onQuote }) {
  const [search, setSearch] = useState("");
  const [page, setPage] = useState(0);
  const searchField = useRef(null);
  const pageCheckbox = useRef(null);
  const exportAlert = useRef(null);
  useLayoutEffect(() => {
    if (exportError) exportAlert.current.scrollIntoView({ block: "nearest" });
  }, [exportError]);
  const query = search.trim().toLowerCase();
  const entries = catalogEntries(products, categories, query);
  const pageCount = Math.ceil(entries.length / pageSize);
  const currentPage = Math.min(page, Math.max(0, pageCount - 1));
  if (page !== currentPage) setPage(currentPage);
  const visible = entries.slice(currentPage * pageSize, (currentPage + 1) * pageSize);
  const selectedOnPage = visible.filter(({ product }) => selection.has(product.id)).length;
  const allChecked = selectedOnPage ? selectedOnPage === visible.length || "indeterminate" : false;
  const setQuery = (text) => {
    setPage(0);
    setSearch(text);
  };
  return (
    <>
      <Card as="dl" className="metrics catalog-metrics">
        <Metric label="商品总数" value={products.length} />
        <Metric label="SKU 总数" value={products.reduce((count, item) => count + item.skus.length, 0)} />
        <Metric label="市场平台" value={marketCount} />
      </Card>
      <Card className="catalog-surface">
        <div className="surface-bar">
          <h2 id="product-list-title">
            {query ? "匹配商品" : "全部商品"}<span className="list-count" aria-live="polite">{numbers.format(entries.length)} 项</span>
          </h2>
          <InputGroup className="tw:w-[min(100%,320px)] tw:max-[480px]:w-full">
            <InputGroupAddon className="tw:pl-3 tw:pr-0" aria-hidden="true"><SearchIcon className="icon" /></InputGroupAddon>
            <InputGroupInput id="product-search" ref={searchField} type="search" value={search} aria-label="搜索商品"
              aria-description="用空格组合关键词，例如「收纳盒 蓝色」。" placeholder="搜索商品、分类或 SKU"
              onChange={(event) => setQuery(event.target.value)} />
          </InputGroup>
        </div>
        {(visible.length > 0 || selection.size > 0) && (
          <div className="surface-bar archive-bar" data-pinned={selection.size > 0 || undefined}>
            <FieldLabel className="product-check" htmlFor="archive-select-page">
              <Checkbox id="archive-select-page" disabled={!visible.length} checked={allChecked} ref={pageCheckbox}
                onCheckedChange={(checked) => onSelect(visible.map(({ product }) => product.id), checked)} />全选本页
            </FieldLabel>
            <div className="table-actions">
              {selection.size > 0 && (
                <Button type="button" variant="ghost" onClick={() => {
                  (visible.length ? pageCheckbox.current : searchField.current).focus();
                  onClearSelection();
                }}>清除选择</Button>
              )}
              <Button type="button" variant="outline" busyIndicator busyLabel="正在导出…"
                disabled={!selection.size || Boolean(archiveAction)}
                aria-describedby={exportError ? "product-export-error" : undefined}
                aria-busy={archiveAction === "export" || undefined} onClick={() => onExport()}>
                {selection.size ? `导出所选 ZIP（${selection.size}）` : "导出所选 ZIP"}
              </Button>
            </div>
          </div>
        )}
        {exportError && (
          <StatusAlert id="product-export-error" ref={exportAlert} role="alert" variant="destructive"
            className="tw:mx-4 tw:my-3 tw:w-auto tw:scroll-mb-3">
            {exportError}
          </StatusAlert>
        )}
        {visible.length ? (
          <Table role="table" containerProps={{ className: "table-wrap", role: "region", "aria-labelledby": "product-list-title", tabIndex: 0 }}>
            <TableHeader role="rowgroup">
              <TableRow role="row">
                <TableHead scope="col">商品</TableHead><TableHead scope="col">分类</TableHead><TableHead scope="col" className="numeric">SKU</TableHead>
                <TableHead scope="col">最近更新</TableHead><TableHead scope="col" className="actions-heading">操作</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody id="product-rows" role="rowgroup">
              {visible.map((entry) => (
                <ProductRow key={`${entry.product.id}:${query}`} entry={entry} query={query} imageURL={imageURL}
                  selected={selection.has(entry.product.id)} onSelect={onSelect} onCopy={onCopy} onQuote={onQuote} />
              ))}
            </TableBody>
          </Table>
        ) : <CatalogEmpty query={query} clearSearch={() => { setQuery(""); searchField.current.focus(); }} />}
        {pageCount > 1 && (
          <Pagination label="商品档案分页" status={`${currentPage + 1} / ${pageCount}`}
            hasPrevious={currentPage > 0} hasNext={currentPage < pageCount - 1}
            onPrevious={() => setPage(currentPage - 1)} onNext={() => setPage(currentPage + 1)} />
        )}
      </Card>
    </>
  );
}
