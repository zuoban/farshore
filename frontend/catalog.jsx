import React, { useRef, useState } from "react";

const pageSize = 50;
const numbers = new Intl.NumberFormat("zh-CN");
const dates = new Intl.DateTimeFormat("zh-CN", { dateStyle: "medium" });

function Icon({ name }) {
  return <svg className="icon" aria-hidden="true"><use href={`#icon-${name}`} /></svg>;
}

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
    const matches = product.skus.filter((sku) => {
      const code = sku.code.toLowerCase();
      const variant = sku.name.toLowerCase();
      return required.every((term) => code.includes(term) || variant.includes(term));
    });
    if (matches.length) entries.push({ product, category, matches });
  }
  return entries;
}

function Metric({ icon, label, value }) {
  return (
    <div>
      <dt><span className="metric-icon"><Icon name={icon} /></span>{label}</dt>
      <dd>{numbers.format(value)}</dd>
    </div>
  );
}

function TableCell({ label, numeric, children }) {
  return (
    <td role="cell" className={numeric ? "numeric" : undefined}>
      <span className="table-label" aria-hidden="true">{label}</span>
      {children}
    </td>
  );
}

function SKUChoice({ product, matches, code, setCode }) {
  if (!matches) return numbers.format(product.skus.length);
  return (
    <div className="catalog-match">
      <small>匹配 SKU · {matches.length} / {product.skus.length}</small>
      {matches.length === 1 ? (
        <span>
          <span className="ledger-code">{matches[0].code}</span>
          {matches[0].name !== matches[0].code && ` · ${matches[0].name}`}
        </span>
      ) : (
        <span className="select-control">
          <select aria-label={`${product.name}：选择要定价的 SKU`} value={code} onChange={(event) => setCode(event.target.value)}>
            <option value="" disabled>选择要定价的 SKU</option>
            {matches.map((sku) => (
              <option key={sku.code} value={sku.code}>{sku.code}{sku.name !== sku.code && ` · ${sku.name}`}</option>
            ))}
          </select>
          <Icon name="chevron-down" />
        </span>
      )}
    </div>
  );
}

function ProductRow({ entry, query, selected, onSelect, onCopy, onQuote }) {
  const { product, category, matches } = entry;
  const [pickedCode, setCode] = useState("");
  const defaultCode = matches?.length === 1 ? matches[0].code : matches?.find((sku) => sku.code.toLowerCase() === query)?.code;
  const code = (matches?.some((sku) => sku.code === pickedCode) ? pickedCode : defaultCode) ?? "";
  const canQuote = !matches || Boolean(code);
  return (
    <tr role="row" data-selected={selected}>
      <th role="rowheader" scope="row" className="row-heading">
        <label className="product-name product-check">
          <input type="checkbox" name="archive-product" value={product.id} checked={selected}
            aria-label={`选择 ${product.name}`} onChange={(event) => onSelect([product.id], event.target.checked)} />
          {product.coverId ? (
            <img className="thumbnail" src={`/api/images/${product.coverId}`} alt="" loading="lazy" />
          ) : (
            <span className="thumbnail"><Icon name="package" /></span>
          )}
          <strong>{product.name}</strong>
        </label>
      </th>
      <TableCell label="分类"><span className="category-chip">{category || "未分类"}</span></TableCell>
      <TableCell label="SKU" numeric><SKUChoice product={product} matches={matches} code={code} setCode={setCode} /></TableCell>
      <TableCell label="最近更新">
        <time dateTime={new Date(product.updatedAt).toISOString()}>{dates.format(product.updatedAt)}</time>
      </TableCell>
      <td role="cell" className="row-actions">
        <a className="button text-button" href={`#products/${product.id}/edit`} aria-label={`编辑 ${product.name}`}>编辑</a>
        <button type="button" className="button text-button" aria-label={`复制 ${product.name}`}
          onClick={(event) => onCopy(product.id, event.currentTarget)}>复制</button>
        <button type="button" className="button catalog-quote" disabled={!canQuote}
          aria-label={canQuote ? `查看 ${product.name}${code ? ` ${code}` : ""} 的定价` : `请先选择 ${product.name} 要定价的 SKU`}
          onClick={() => onQuote(product.id, code)}>定价<Icon name="arrow" /></button>
      </td>
    </tr>
  );
}

function CatalogEmpty({ query, clearSearch }) {
  return (
    <div className="empty catalog-empty">
      <span className="empty-icon"><Icon name={query ? "search" : "package"} /></span>
      <h3>{query ? "没有匹配的商品" : "还没有商品"}</h3>
      <p>{query ? "试试减少关键词，或换个商品名称、分类或 SKU 编码" : "建立商品档案后，即可录入 SKU 成本、管理箱规和计算报价"}</p>
      {query ? (
        <button type="button" className="button secondary" onClick={clearSearch}>清除搜索</button>
      ) : (
        <a className="button secondary" href="#products/new">添加第一个商品<Icon name="arrow" /></a>
      )}
    </div>
  );
}

export function Catalog({ products, categories, marketCount, selection, archiveAction, onSelect, onClearSelection, onExport, onCopy, onQuote }) {
  const [search, setSearch] = useState("");
  const [page, setPage] = useState(0);
  const searchField = useRef(null);
  const pageCheckbox = useRef(null);
  const query = search.trim().toLowerCase();
  const entries = catalogEntries(products, categories, query);
  const pageCount = Math.ceil(entries.length / pageSize);
  const currentPage = Math.min(page, Math.max(0, pageCount - 1));
  if (page !== currentPage) setPage(currentPage);
  const visible = entries.slice(currentPage * pageSize, (currentPage + 1) * pageSize);
  const selectedOnPage = visible.filter(({ product }) => selection.has(product.id)).length;
  const setQuery = (text) => {
    setPage(0);
    setSearch(text);
  };
  return (
    <>
      <dl className="metrics catalog-metrics">
        <Metric icon="package" label="商品总数" value={products.length} />
        <Metric icon="category" label="SKU 总数" value={products.reduce((count, item) => count + item.skus.length, 0)} />
        <Metric icon="globe" label="已配置市场平台" value={marketCount} />
      </dl>
      <div className="surface catalog-surface">
        <div className="surface-bar">
          <h2 id="product-list-title">
            {query ? "匹配商品" : "全部商品"}<span className="count" aria-live="polite">{numbers.format(entries.length)} 项</span>
          </h2>
          <label className="search catalog-search">
            <Icon name="search" />
            <input id="product-search" ref={searchField} type="search" value={search} aria-label="搜索商品"
              aria-description="用空格组合关键词，例如「收纳盒 蓝色」。" placeholder="名称、分类或 SKU，空格组合"
              onChange={(event) => setQuery(event.target.value)} />
          </label>
        </div>
        {(visible.length > 0 || selection.size > 0) && (
          <div className="surface-bar archive-bar">
            <label className="product-check">
              <input type="checkbox" disabled={!visible.length} checked={visible.length > 0 && selectedOnPage === visible.length}
                ref={(element) => {
                  pageCheckbox.current = element;
                  if (element) element.indeterminate = selectedOnPage > 0 && selectedOnPage < visible.length;
                }}
                onChange={(event) => onSelect(visible.map(({ product }) => product.id), event.target.checked)} />全选本页
            </label>
            <div className="table-actions">
              {selection.size > 0 && (
                <button type="button" className="button text-button" onClick={() => {
                  (visible.length ? pageCheckbox.current : searchField.current).focus();
                  onClearSelection();
                }}>清除选择</button>
              )}
              <button type="button" className="button secondary" disabled={!selection.size || Boolean(archiveAction)} onClick={() => onExport()}>
                {archiveAction === "export" ? "正在导出…" : selection.size ? `导出所选 ZIP（${selection.size}）` : "导出所选 ZIP"}
              </button>
            </div>
          </div>
        )}
        {visible.length ? (
          <div className="table-wrap" role="region" aria-labelledby="product-list-title" tabIndex={0}>
            <table role="table">
              <thead role="rowgroup">
                <tr role="row">
                  <th scope="col">商品</th><th scope="col">分类</th><th scope="col" className="numeric">SKU</th>
                  <th scope="col">最近更新</th><th scope="col" className="actions-heading">操作</th>
                </tr>
              </thead>
              <tbody id="product-rows" role="rowgroup">
                {visible.map((entry) => (
                  <ProductRow key={`${entry.product.id}:${query}`} entry={entry} query={query}
                    selected={selection.has(entry.product.id)} onSelect={onSelect} onCopy={onCopy} onQuote={onQuote} />
                ))}
              </tbody>
            </table>
          </div>
        ) : <CatalogEmpty query={query} clearSearch={() => { setQuery(""); searchField.current.focus(); }} />}
        {pageCount > 1 && (
          <nav className="table-actions product-pages" aria-label="商品档案分页">
            <button type="button" className="button secondary" disabled={currentPage === 0} onClick={() => setPage(currentPage - 1)}>上一页</button>
            <span className="muted" aria-live="polite">{currentPage + 1} / {pageCount}</span>
            <button type="button" className="button secondary" disabled={currentPage === pageCount - 1} onClick={() => setPage(currentPage + 1)}>下一页</button>
          </nav>
        )}
      </div>
    </>
  );
}
