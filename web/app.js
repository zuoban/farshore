"use strict";

const byId = (id) => document.getElementById(id);
const workspace = byId("workspace");
const navToggle = byId("nav-toggle");
const navMenu = byId("workspace-menu");
const commandPalette = byId("command-palette");
const commandSearch = byId("command-search");
const commandList = byId("command-list");
const commandClear = byId("command-clear");
if (/Mac|iOS|iPhone|iPad|iPod/i.test(navigator.userAgentData?.platform || navigator.platform)) {
  byId("command-shortcut").textContent = "⌘K";
}
function normalizeCommandText(text) {
  // Pinyin keyboards use v for ü. Keep that distinction when removing tone marks.
  return text.normalize("NFKD").toLowerCase()
    .replace(/u\u0308/g, "v")
    .replace(/\p{M}+/gu, "")
    .replace(/([a-z])['’](?=[a-z])/g, "$1");
}

function commandSearchKey(label, pinyin) {
  let key = label.replace(/\s+/g, "");
  if (pinyin) {
    const syllables = pinyin.split(/\s+/);
    key += ` ${syllables.join("")} ${syllables.map((syllable) => syllable[0]).join("")}`;
  }
  return normalizeCommandText(key);
}

function commandGroup(id, links) {
  const options = Array.from(links, (link) => {
    const label = link.textContent.trim();
    const option = node("div", label, "command-option");
    option.dataset.search = commandSearchKey(label, link.dataset.pinyin);
    option.id = `command-option-${link.hash.slice(1).replace("/", "-")}`;
    option.setAttribute("role", "option");
    option.setAttribute("aria-selected", "false");
    option.dataset.hash = link.hash;
    option.prepend(link.querySelector(".icon").cloneNode(true));
    return option;
  });
  return { list: byId(id), options };
}
const commandGroups = [
  commandGroup("command-pages", navMenu.querySelectorAll("a[data-view]")),
  commandGroup("command-create", document.querySelectorAll('#products .page-header a[href="#products/new"], #purchase-orders .page-header a[href="#purchase-orders/new"]')),
];
const recentCommandList = byId("command-recent");
const recentCommands = [];
const maxRecentCommands = 3;
const loginView = byId("login-view");
const categoryDialog = byId("category-dialog");
const marketDialog = byId("market-dialog");
const rateDialog = byId("rate-dialog");
const shippingMarkDialog = byId("shipping-mark-dialog");
const productForm = byId("product-form");
const categoryForm = byId("category-form");
const marketForm = byId("market-form");
const rateForm = byId("rate-form");
const dialogs = [categoryDialog, marketDialog, rateDialog, shippingMarkDialog];
const dialogDrafts = new WeakMap();
const unsavedDrafts = new Map();
let draftDatabase;
let dialogOpenRequest = 0;
let productEditor;
let productMutation;
let skuDrag;
const syncRates = byId("sync-rates");
const skuTable = byId("sku-table");
const coverUpload = byId("cover-upload");
const quoteProduct = byId("quote-product");
const quoteSKU = byId("quote-sku");
const quoteExport = byId("quote-export");
const profitForm = byId("order-profit-form");
const profitLines = byId("profit-lines");
const calculateProfit = byId("calculate-profit");
const maxProfitLines = 100;
let profitRequest = 0;
const maxProductImageBytes = 48 * 1024 * 1024;
const uploadUnits = 1024 * 1024;
const productsPerPage = 50;
const archiveSelection = new Set();
const productImportDialog = byId("product-import-dialog");
const productImportForm = byId("product-import-form");
let archiveAction = "";
const quoteRateSources = {
  fixed: "固定汇率", manual: "手填汇率", manual_fallback: "手填备用", coinbase: "Coinbase", unavailable: "缺少汇率",
};
const views = new Set(["products", "product-editor", "sku-labels", "categories", "pricing", "order-profit", "purchase-orders", "purchase-editor", "markets", "rates", "shipping-mark", "mcp"]);
const skuLabelSelection = byId("sku-label-selection");
const skuLabelOutput = byId("sku-label-output");
const printSKULabels = byId("print-sku-labels");
const skuLabelsPerPage = 8;
const skuLabelGraphemes = typeof Intl.Segmenter === "function" ? new Intl.Segmenter("zh-CN", { granularity: "grapheme" }) : null;
let skuLabelProduct;
let skuLabelRequest = 0;
const purchaseForm = byId("purchase-form");
const purchaseLines = byId("purchase-lines");
const purchaseFilters = byId("purchase-filters");
const purchaseListPath = "/purchase-orders";
const purchasesPerPage = 50;
const maxPurchaseLines = 100;
const purchaseState = { listRequest: 0, editorRequest: 0, offset: 0, filters: "", savedID: 0, order: null };
const purchaseSkuDialog = byId("purchase-sku-dialog");
const purchaseSkuOptions = byId("purchase-sku-options");
const shippingMarkForm = byId("shipping-mark-form");
const shippingMarksPath = "/shipping-marks";
const shippingMarkState = { items: new Map(), editing: null, sequence: 0 };
const mcpState = { source: "", token: "", busy: false, failed: false, sequence: 0 };
const state = {
  products: [], categories: [], markets: [], rates: [], view: "products", canonicalHash: "#products",
  categoryId: 0, marketId: 0, rateRequest: 0, syncingRates: false, productRequest: 0, productPage: 0,
  productImages: new Map(), selectedProduct: 0, selectedSKU: "", quoteRequest: 0,
};
const numbers = new Intl.NumberFormat("zh-CN", { maximumFractionDigits: 8 });
const dates = new Intl.DateTimeFormat("zh-CN", { dateStyle: "medium" });
const rateDates = new Intl.DateTimeFormat("zh-CN", { dateStyle: "short", timeStyle: "short" });
const moneyFormats = [0, 1, 2, 3].map((digits) => new Intl.NumberFormat("zh-CN", {
  minimumFractionDigits: digits, maximumFractionDigits: digits,
}));

function node(tag, value, className) {
  const element = document.createElement(tag);
  if (value !== undefined) element.textContent = value;
  if (className) element.className = className;
  return element;
}

function appendSKUCaption(label, code, name) {
  label.append(node("span", code, "ledger-code"));
  if (name !== code) label.append(` · ${name}`);
}

function skuOption(sku) {
  return new Option(sku.name === sku.code ? sku.code : `${sku.code} · ${sku.name}`, sku.code);
}

function icon(name) {
  const namespace = "http://www.w3.org/2000/svg";
  const element = document.createElementNS(namespace, "svg");
  const use = document.createElementNS(namespace, "use");
  element.setAttribute("class", "icon");
  element.setAttribute("aria-hidden", "true");
  use.setAttribute("href", `#icon-${name}`);
  element.append(use);
  return element;
}

function button(text, action, id) {
  const element = node("button", text, "button text-button");
  element.type = "button";
  element.dataset.action = action;
  element.dataset.id = id;
  return element;
}

function cell(row, value) {
  const element = row.insertCell();
  if (value instanceof Node) element.append(value);
  else element.textContent = value;
  return element;
}

function rowHeading(row, ...content) {
  const heading = node("th", undefined, "row-heading");
  heading.scope = "row";
  heading.append(...content);
  row.append(heading);
}

function renderRows(id, rows) {
  const body = byId(id);
  const headings = body.closest("table").tHead.rows[0].cells;
  for (const row of rows.children) {
    row.setAttribute("role", "row");
    for (const [index, column] of Array.from(row.cells).entries()) {
      column.setAttribute("role", column.tagName === "TH" ? "rowheader" : "cell");
      if (column.tagName === "TH" || column.colSpan > 1) continue;
      const heading = headings[index];
      if (heading.classList.contains("actions-heading")) {
        column.classList.add("row-actions");
        continue;
      }
      column.classList.toggle("numeric", heading.classList.contains("numeric"));
      const label = node("span", heading.textContent, "table-label");
      label.setAttribute("aria-hidden", "true");
      column.prepend(label);
    }
  }
  body.replaceChildren(rows);
}

function message(element, value = "") {
  element.textContent = value;
  element.hidden = !value;
}

function notice(value = "", error = false) {
  const element = byId("notice");
  element.classList.toggle("error", error);
  message(element, value);
}

async function request(path, options = {}, responseType = "json") {
  const init = { ...options };
  if (options.body && !(options.body instanceof FormData)) {
    init.headers = { "Content-Type": "application/json" };
    init.body = JSON.stringify(options.body);
  }
  const response = await fetch(`/api${path}`, init);
  if (response.status === 401 && path !== "/session") await showLogin();
  if (response.status === 204) return null;
  if (response.ok && responseType === "blob") return response.blob();
  const payload = await response.json().catch(() => null);
  if (!response.ok) throw Object.assign(new Error(payload?.error || `请求失败（${response.status}）`), { status: response.status });
  return payload;
}

async function showLogin() {
  archiveSelection.clear();
  productImportDialog.close();
  closeCommandPalette();
  recentCommands.length = 0;
  recentCommandList.replaceChildren();
  recentCommandList.parentElement.hidden = true;
  commandSearch.value = "";
  dialogOpenRequest++;
  workspace.hidden = true;
  shippingMarkState.sequence++;
  shippingMarkState.items.clear();
  shippingMarkState.editing = null;
  byId("shipping-mark-rows").replaceChildren();
  closeProductEditor();
  clearSKULabels();
  await Promise.all(dialogs.map((dialog) => closeDialog(dialog)));
  state.quoteRequest++;
  state.rateRequest++;
  state.productRequest++;
  Object.assign(mcpState, { source: "", token: "", busy: false, failed: false, sequence: mcpState.sequence + 1 });
  byId("mcp-token").type = "password";
  renderMCP();
  state.products = [];
  state.productPage = 0;
  state.categories = [];
  state.markets = [];
  state.rates = [];
  state.selectedProduct = 0;
  state.selectedSKU = "";
  resetOrderProfit();
  resetPurchases();
  byId("product-rows").replaceChildren();
  byId("category-rows").replaceChildren();
  byId("market-rows").replaceChildren();
  byId("rate-rows").replaceChildren();
  byId("quote-rows").replaceChildren();
  quoteProduct.replaceChildren();
  quoteSKU.replaceChildren();
  productForm.reset();
  productForm.elements.categoryId.replaceChildren(new Option("未分类", 0));
  categoryForm.reset();
  marketForm.reset();
  rateForm.reset();
  shippingMarkForm.reset();
  for (const block of [...skuTable.tBodies]) block.remove();
  byId("startup").hidden = true;
  loginView.hidden = false;
  byId("login-form").elements.code.focus();
}

async function start() {
  const session = await request("/session");
  byId("logout").hidden = !session.required;
  if (!session.authenticated) {
    await showLogin();
    return;
  }
  const [products, categories, markets, rates] = await Promise.all([
    request("/products?summary=1"), request("/categories"), request("/markets"), request("/exchange-rates"),
  ]);
  state.products = products;
  state.categories = categories.sort(categorySort);
  state.markets = markets;
  state.rates = rates;
  byId("startup").hidden = true;
  loginView.hidden = true;
  workspace.hidden = false;
  navigate();
}

function setNavExpanded(open) {
  navToggle.setAttribute("aria-expanded", String(open));
}

function navigate(focusHeading = false) {
  closeCommandPalette();
  setNavExpanded(false);
  const hash = location.hash.slice(1);
  const productRoute = hash.match(/^products\/(?:new(\?from=pricing)?|([1-9]\d*)\/edit)$/);
  const purchaseRoute = hash.match(/^purchase-orders\/(new|[1-9]\d*)$/);
  const labelRoute = hash.match(/^products\/([1-9]\d*)\/labels$/);
  closeProductEditor();
  clearSKULabels();
  purchaseSkuDialog.close();
  productImportDialog.close();
  purchaseState.editorRequest++;
  const routedView = productRoute ? "product-editor" : purchaseRoute ? "purchase-editor" : labelRoute ? "sku-labels" : null;
  state.view = routedView || (views.has(hash) && !hash.endsWith("-editor") && hash !== "sku-labels" ? hash : "products");
  state.canonicalHash = `#${routedView ? hash.split("?", 1)[0] : state.view}`;
  notice();
  if (productRoute) openProductEditor(hash, Number(productRoute[2]) || 0, Boolean(productRoute[1]));
  if (purchaseRoute) openPurchaseEditor(purchaseRoute[1]);
  if (labelRoute) openSKULabels(labelRoute[1]);
  for (const view of views) byId(view).hidden = view !== state.view;
  const navView = productRoute || labelRoute ? "products" : purchaseRoute ? "purchase-orders" : state.view;
  for (const link of navMenu.querySelectorAll("[data-view]")) {
    if (link.dataset.view === navView) {
      link.setAttribute("aria-current", "page");
      byId("nav-current").textContent = link.textContent;
    } else link.removeAttribute("aria-current");
  }
  const heading = byId(`${state.view}-title`);
  document.title = `${heading.textContent} · Farshore 远岸`;
  if (focusHeading) {
    heading.focus({ preventScroll: true });
    window.scrollTo(0, 0);
  }
  render();
  if (focusHeading && ["products", "pricing", "order-profit"].includes(state.view)) refreshProducts();
  if (state.view === "order-profit") clearOrderProfitResult();
  if (state.view === "purchase-orders") loadPurchaseOrders();
  if (state.view === "purchase-editor") refreshProducts();
  if (state.view === "markets") refreshPendingFixedFees();
  if (state.view === "rates") refreshRates();
  if (state.view === "shipping-mark") loadShippingMarks();
  if (state.view === "mcp") updateMCP();
}

async function refreshProducts(imported = 0) {
  await productMutation;
  const sequence = ++state.productRequest;
  try {
    const [products, categories] = await Promise.all([
      request("/products?summary=1"), imported ? request("/categories") : null,
    ]);
    if (workspace.hidden) return;
    if (categories) {
      state.categories = categories.sort(categorySort);
      if (state.view === "categories") renderCategories();
    }
    if (sequence !== state.productRequest || (!categories && JSON.stringify(products) === JSON.stringify(state.products))) return;
    if (archiveSelection.size) {
      const missing = new Set(archiveSelection);
      for (const { id } of products) missing.delete(id);
      for (const id of missing) archiveSelection.delete(id);
    }
    state.products = products;
    if (state.view === "order-profit") clearOrderProfitResult();
    if (["products", "pricing", "order-profit"].includes(state.view)) render();
    if (state.view === "purchase-editor" && !purchaseForm.hidden) updatePurchaseCatalog();
  } catch (error) {
    if (sequence === state.productRequest && !workspace.hidden) {
      notice(imported ? `已导入 ${imported} 个商品，但列表刷新失败，请刷新页面查看。` : error.message, true);
    }
  }
}

function render() {
  if (state.view === "products") renderProducts();
  if (state.view === "categories") renderCategories();
  if (state.view === "markets") renderMarkets();
  if (state.view === "pricing") renderPricing();
  if (state.view === "order-profit") renderOrderProfit();
  if (state.view === "rates") renderRates();
}

function renderShippingMarks() {
  const { items } = shippingMarkState;
  const rows = document.createDocumentFragment();
  for (const item of items.values()) {
    const row = node("tr");
    rowHeading(row, node("strong", item.name));
    cell(row, node("span", item.text || "—", "shipping-mark-preview")).classList.add("span-all");
    const edit = button("编辑", "edit-shipping-mark", item.id);
    edit.setAttribute("aria-label", `编辑唛头 ${item.name}`);
    cell(row, edit);
    rows.append(row);
  }
  renderRows("shipping-mark-rows", rows);
  byId("shipping-mark-count").textContent = `${numbers.format(items.size)} 项`;
  byId("shipping-mark-table").hidden = !items.size;
  byId("shipping-mark-empty").hidden = Boolean(items.size);
  byId("add-shipping-mark").disabled = false;
  byId("shipping-mark-retry").hidden = true;
  message(byId("shipping-mark-status"));
}

async function loadShippingMarks() {
  const sequence = ++shippingMarkState.sequence;
  const current = () => sequence === shippingMarkState.sequence && state.view === "shipping-mark" && !workspace.hidden;
  const status = byId("shipping-mark-status");
  byId("add-shipping-mark").disabled = true;
  byId("shipping-mark-table").hidden = true;
  byId("shipping-mark-empty").hidden = true;
  byId("shipping-mark-retry").hidden = true;
  byId("shipping-mark-count").textContent = "";
  status.classList.remove("error");
  message(status, "正在读取唛头…");
  try {
    const items = await request(shippingMarksPath);
    if (!current()) return;
    shippingMarkState.items.clear();
    for (const item of items) shippingMarkState.items.set(item.id, item);
    renderShippingMarks();
  } catch (error) {
    if (!current()) return;
    status.classList.add("error");
    message(status, error.message);
    byId("shipping-mark-retry").hidden = false;
  }
}

function renderMCP() {
  const { source, token, busy, failed } = mcpState;
  const managed = source === "managed";
  const fromEnvironment = source === "environment";
  const status = byId("mcp-state");
  status.dataset.source = source;
  status.textContent = source === "disabled" ? "未启用" : source ? "已启用" : failed ? "读取失败" : "读取中";
  const descriptions = {
    disabled: "生成一个 token 即可启用 MCP。",
    managed: "远岸正在使用网页生成的 token。重新生成会让旧 token 立即失效。",
    environment: "当前凭据来自服务器的 MCP_TOKEN 环境变量。请从部署配置获取或更换 token。",
  };
  byId("mcp-state-description").textContent = descriptions[source] || (failed ? "无法获取当前配置。" : "正在读取 MCP 状态。");
  const generate = byId("mcp-generate");
  generate.hidden = !source || fromEnvironment;
  generate.disabled = busy;
  generate.textContent = managed ? "重新生成 token" : "生成并启用";
  byId("mcp-revoke").hidden = !managed;
  byId("mcp-revoke").disabled = busy;
  byId("mcp-retry").hidden = !failed;
  byId("mcp-retry").disabled = busy;

  const tokenInput = byId("mcp-token");
  tokenInput.value = token;
  byId("mcp-toggle-token").textContent = tokenInput.type === "password" ? "显示" : "隐藏";
  byId("mcp-secret").hidden = !token;
  const header = byId("mcp-header");
  header.type = token ? tokenInput.type : "text";
  header.value = token ? `Bearer ${token}` : "Bearer <你的 token>";
  byId("mcp-copy-header").hidden = !token;
}

async function updateMCP(method = "GET") {
  if (mcpState.busy) return;
  const sequence = ++mcpState.sequence;
  mcpState.busy = true;
  mcpState.failed = false;
  renderMCP();
  try {
    const result = await request(method === "GET" ? "/mcp/config" : "/mcp/token", { method });
    if (sequence !== mcpState.sequence) return;
    mcpState.source = result?.source || "disabled";
    if (method !== "GET" || mcpState.source !== "managed") {
      mcpState.token = result?.token || "";
      byId("mcp-token").type = "password";
    }
    if (state.view === "mcp" && method !== "GET") {
      notice(method === "POST" ? "新 token 已生效。请复制并保存。" : "token 已撤销，MCP 已关闭。");
    }
  } catch (error) {
    if (sequence !== mcpState.sequence) return;
    mcpState.failed = method === "GET";
    if (state.view === "mcp") notice(error.message, true);
  } finally {
    if (sequence === mcpState.sequence) {
      mcpState.busy = false;
      renderMCP();
    }
  }
}

async function copyMCPField(field) {
  try {
    if (navigator.clipboard) {
      await navigator.clipboard.writeText(field.value);
    } else {
      const type = field.type;
      if (type === "password") field.type = "text";
      field.focus();
      field.select();
      const copied = document.execCommand("copy");
      if (type === "password") field.type = type;
      if (!copied) throw new Error();
    }
    if (state.view === "mcp") notice("已复制到剪贴板。");
  } catch {
    if (state.view === "mcp") notice("无法访问剪贴板，请选中文本后手动复制。", true);
  }
}

function searchCatalog(query, categoryName) {
  if (!query) return { items: state.products };
  const terms = query.split(/\s+/);
  const skuMatches = new Map();
  const items = state.products.filter((item) => {
    const name = item.name.toLowerCase();
    const category = categoryName(item).toLowerCase();
    const remaining = terms.filter((term) => !name.includes(term) && !category.includes(term));
    // A product-level match needs no variant choice, unless the query is a SKU code.
    if (!remaining.length && !item.skus.some((sku) => sku.code.toLowerCase() === query)) return true;
    const required = remaining.length ? remaining : terms;
    const matches = item.skus.filter((sku) => {
      const code = sku.code.toLowerCase();
      const variant = sku.name.toLowerCase();
      return required.every((term) => code.includes(term) || variant.includes(term));
    });
    if (!matches.length) return false;
    skuMatches.set(item.id, matches);
    return true;
  });
  return { items, skuMatches };
}

function catalogSkuChoice(item, matches, query, quote) {
  const field = node("div", undefined, "catalog-match");
  field.append(node("small", `匹配 SKU：${matches.length} / ${item.skus.length}`));
  const choose = (code) => {
    quote.disabled = !code;
    quote.dataset.sku = code;
    quote.setAttribute("aria-label", code ? `查看 ${item.name} ${code} 的定价` : `请先选择 ${item.name} 要定价的 SKU`);
  };
  if (matches.length === 1) {
    const [sku] = matches;
    const caption = node("span");
    appendSKUCaption(caption, sku.code, sku.name);
    field.append(caption);
    choose(sku.code);
  } else {
    const control = node("span", undefined, "select-control");
    const select = node("select");
    select.setAttribute("aria-label", `${item.name}：选择要定价的 SKU`);
    const prompt = new Option("选择要定价的 SKU", "", true, true);
    prompt.disabled = true;
    select.add(prompt);
    for (const sku of matches) {
      const option = skuOption(sku);
      select.add(option);
      if (sku.code.toLowerCase() === query) option.selected = true;
    }
    choose(select.value);
    select.addEventListener("change", () => choose(select.value));
    control.append(select, icon("chevron-down"));
    field.append(control);
  }
  return field;
}

function renderProducts() {
  const search = byId("product-search").value.trim().toLowerCase();
  const categoryNames = new Map(state.categories.map((item) => [item.id, item.name]));
  const categoryName = (item) => categoryNames.get(item.categoryId) ?? item.category;
  const { items, skuMatches } = searchCatalog(search, categoryName);
  byId("metric-products").textContent = numbers.format(state.products.length);
  byId("metric-skus").textContent = numbers.format(state.products.reduce((count, item) => count + item.skus.length, 0));
  byId("metric-markets").textContent = numbers.format(state.markets.length);
  byId("product-list-label").textContent = search ? "匹配商品" : "全部商品";
  byId("product-count").textContent = `${numbers.format(items.length)} 项`;
  const pages = Math.ceil(items.length / productsPerPage);
  state.productPage = Math.max(0, Math.min(state.productPage, pages - 1));
  const first = state.productPage * productsPerPage;
  const rows = document.createDocumentFragment();
  for (const item of items.slice(first, first + productsPerPage)) {
    const row = node("tr");
    const name = node("label", undefined, "product-name product-check");
    const choice = node("input");
    choice.type = "checkbox";
    choice.name = "archive-product";
    choice.value = item.id;
    choice.checked = archiveSelection.has(item.id);
    choice.setAttribute("aria-label", `选择 ${item.name}`);
    name.append(choice);
    if (item.coverId) {
      const cover = node("img", undefined, "thumbnail");
      cover.src = `/api/images/${item.coverId}`;
      cover.alt = "";
      cover.loading = "lazy";
      name.append(cover);
    } else {
      const placeholder = node("span", undefined, "thumbnail");
      placeholder.append(icon("package"));
      name.append(placeholder);
    }
    name.append(node("strong", item.name));
    rowHeading(row, name);
    cell(row, categoryName(item) || "—");
    const quote = button("定价", "quote-product", item.id);
    quote.setAttribute("aria-label", `查看 ${item.name} 的定价`);
    const matches = skuMatches?.get(item.id);
    cell(row, matches ? catalogSkuChoice(item, matches, search, quote) : numbers.format(item.skus.length));
    const updated = node("time", dates.format(item.updatedAt));
    updated.dateTime = new Date(item.updatedAt).toISOString();
    cell(row, updated);
    const actions = row.insertCell();
    const edit = node("a", "编辑", "button text-button");
    edit.href = `#products/${item.id}/edit`;
    const copy = button("复制", "copy-product", item.id);
    edit.setAttribute("aria-label", `编辑 ${item.name}`);
    copy.setAttribute("aria-label", `复制 ${item.name}`);
    actions.append(edit, copy, quote);
    rows.append(row);
  }
  renderRows("product-rows", rows);
  updateArchiveControls();
  byId("product-table").hidden = !items.length;
  byId("product-pages").hidden = pages <= 1;
  byId("product-page-label").textContent = `${state.productPage + 1} / ${pages}`;
  byId("previous-products").disabled = state.productPage === 0;
  byId("next-products").disabled = state.productPage >= pages - 1;
  const empty = byId("products-empty");
  empty.hidden = Boolean(items.length);
  empty.classList.toggle("is-searching", Boolean(search));
  byId("products-empty-title").textContent = search ? "没有匹配的商品" : "还没有商品";
  byId("products-empty-text").textContent = search ? "试试减少关键词，或换个商品名称、分类或 SKU 编码" : "先填写商品资料和箱规，再为每个 SKU 录入采购成本";
  byId("empty-new-product").hidden = Boolean(search);
  byId("clear-product-search").hidden = !search;
}

function archiveChoices() {
  return byId("product-rows").querySelectorAll('input[name="archive-product"]');
}

function recordArchiveChoice(choice) {
  const id = Number(choice.value);
  if (choice.checked) archiveSelection.add(id);
  else archiveSelection.delete(id);
}

function updateArchiveControls() {
  const choices = archiveChoices();
  let checked = 0;
  for (const choice of choices) if (choice.checked) checked++;
  const page = byId("select-product-page");
  page.disabled = !choices.length;
  page.checked = choices.length > 0 && checked === choices.length;
  page.indeterminate = checked > 0 && checked < choices.length;
  const count = archiveSelection.size;
  byId("product-selection-tools").hidden = !choices.length && !count;
  byId("clear-product-selection").hidden = !count;
  const download = byId("export-products");
  download.disabled = !count || Boolean(archiveAction);
  download.textContent = archiveAction === "export" ? "正在导出…" : count ? `导出所选 ZIP（${count}）` : "导出所选 ZIP";
  const upload = byId("import-products");
  upload.disabled = Boolean(archiveAction);
  upload.textContent = archiveAction === "import" ? "正在导入…" : "导入 ZIP";
}

async function transferProducts(archive) {
  if (archiveAction || (!archive && !archiveSelection.size)) return;
  archiveAction = archive ? "import" : "export";
  updateArchiveControls();
  try {
    if (archive) {
      const { created, overwritten, skipped, imported } = await request("/products/import", { method: "POST", body: archive });
      if (workspace.hidden) return;
      notice(`导入完成：新增 ${created} 个，覆盖 ${overwritten} 个，跳过 ${skipped} 个。`);
      if (imported) await refreshProducts(imported);
    } else {
      const ids = [...archiveSelection];
      const blob = await request("/products/export", { method: "POST", body: { ids } }, "blob");
      if (workspace.hidden) return;
      const link = node("a");
      const url = URL.createObjectURL(blob);
      link.href = url;
      link.download = `farshore-products-${ids.length}.zip`;
      link.click();
      window.setTimeout(() => URL.revokeObjectURL(url), 1000);
      notice(`已生成包含 ${ids.length} 个商品的 ZIP，可在另一台设备的「商品档案」中导入。`);
    }
  } catch (error) {
    if (!workspace.hidden) notice(error.message, true);
  } finally {
    archiveAction = "";
    updateArchiveControls();
  }
}

function renderCategories() {
  const counts = new Map();
  for (const item of state.products) {
    counts.set(item.categoryId, (counts.get(item.categoryId) ?? 0) + 1);
  }
  const rows = document.createDocumentFragment();
  for (const item of state.categories) {
    const row = node("tr");
    rowHeading(row, node("strong", item.name));
    cell(row, numbers.format(counts.get(item.id) ?? 0));
    const edit = button("编辑", "edit-category", item.id);
    edit.setAttribute("aria-label", `编辑分类 ${item.name}`);
    cell(row, edit);
    rows.append(row);
  }
  byId("category-count").textContent = `${numbers.format(state.categories.length)} 项`;
  renderRows("category-rows", rows);
  byId("category-table").hidden = !state.categories.length;
  byId("categories-empty").hidden = Boolean(state.categories.length);
}

function renderMarkets() {
  const rows = document.createDocumentFragment();
  for (const profile of state.markets) {
    const row = node("tr");
    rowHeading(row, node("strong", profile.name), node("span", profile.platform, "muted"));
    cell(row, node("span", profile.currency, "currency-code"));
    cell(row, profile.freightRate === null ? "待配置" : numbers.format(profile.freightRate));
    cell(row, `${numbers.format(profile.feePercent)}%`);
    cell(row, `${numbers.format(profile.discountPercent)}%`);
    cell(row, profile.fixedFeePending ? "待汇率换算" : `${numbers.format(profile.fixedFee)} CNY`);
    cell(row, `${numbers.format(profile.margin)}%`);
    const edit = button("编辑", "edit-market", profile.id);
    edit.setAttribute("aria-label", `编辑 ${profile.name} / ${profile.platform}`);
    cell(row, edit);
    rows.append(row);
  }
  byId("market-count").textContent = `${numbers.format(state.markets.length)} 项`;
  renderRows("market-rows", rows);
  byId("market-table").hidden = !state.markets.length;
  byId("markets-empty").hidden = Boolean(state.markets.length);
}

function renderRates() {
  const rows = document.createDocumentFragment();
  for (const rate of state.rates) {
    const row = node("tr");
    const fixed = rate.currency === "CNY";
    const effective = rate.autoSync ? rate.syncedRate ?? rate.manualRate : rate.manualRate;
    rowHeading(row, node("span", rate.currency, "currency-code"));
    const amount = cell(row, effective === null ? "待同步" : node("strong", numbers.format(effective), "rate-value"));
    if (effective !== null && rate.autoSync) {
      amount.append(node("span", rate.syncedRate === null ? "手填备用" : "Coinbase", "muted"));
    }
    cell(row, fixed || rate.manualRate === null ? "—" : numbers.format(rate.manualRate));
    const status = node("span", fixed ? "固定汇率" : "手动维护", "rate-status");
    if (rate.autoSync) {
      const failed = rate.attemptedAt > rate.syncedAt;
      status.textContent = failed ? "最近同步未更新" : rate.syncedAt ? "自动同步" : "等待首次同步";
      status.classList.add(!failed && rate.syncedAt ? "synced" : "pending");
    }
    cell(row, status);
    if (rate.syncedAt) {
      const time = node("time", rateDates.format(rate.syncedAt));
      time.dateTime = new Date(rate.syncedAt).toISOString();
      cell(row, time);
    } else {
      cell(row, "—");
    }
    const edit = button("编辑", "edit-rate", rate.currency);
    edit.setAttribute("aria-label", `编辑 ${rate.currency} 汇率`);
    cell(row, fixed ? "—" : edit);
    rows.append(row);
  }
  renderRows("rate-rows", rows);
  syncRates.disabled = state.syncingRates || !state.rates.some((rate) => rate.autoSync);
}

async function refreshPendingFixedFees() {
  const previous = state.markets;
  if (!previous.some((market) => market.fixedFeePending)) return;
  try {
    const markets = await request("/markets");
    if (previous !== state.markets || workspace.hidden) return;
    state.markets = markets;
    if (state.view === "markets") renderMarkets();
  } catch (error) {
    if (previous === state.markets && state.view === "markets" && !workspace.hidden) notice(error.message, true);
  }
}

async function refreshRates() {
  if (state.syncingRates || rateForm.dataset.busy) return;
  const sequence = ++state.rateRequest;
  try {
    const rates = await request("/exchange-rates");
    if (sequence !== state.rateRequest || workspace.hidden) return;
    if (JSON.stringify(rates) === JSON.stringify(state.rates)) return;
    state.rates = rates;
    if (state.view === "rates") renderRates();
  } catch (error) {
    if (sequence === state.rateRequest && !workspace.hidden && state.view === "rates") notice(error.message, true);
  }
}

function renderPricing() {
  const item = state.products.find((product) => product.id === state.selectedProduct) || state.products[0];
  byId("pricing-empty").hidden = Boolean(item);
  byId("pricing-content").hidden = !item;
  if (!item) {
    state.quoteRequest++;
    return;
  }
  state.selectedProduct = item.id;
  const entry = item.skus.find((candidate) => candidate.code === state.selectedSKU) || item.skus[0];
  if (!entry) {
    state.quoteRequest++;
    byId("quote-results").hidden = true;
    message(byId("quote-status"), "该商品没有可报价的 SKU");
    return;
  }
  state.selectedSKU = entry.code;
  quoteProduct.replaceChildren(...state.products.map((product) => new Option(product.name, product.id)));
  quoteProduct.value = item.id;
  quoteSKU.replaceChildren(...item.skus.map(skuOption));
  quoteSKU.value = entry.code;
  loadQuotes(item.id, entry.code);
}

async function loadQuotes(id, code, refresh = false) {
  const sequence = ++state.quoteRequest;
  const status = byId("quote-status");
  const results = byId("quote-results");
  if (!refresh) {
    results.hidden = true;
    status.classList.remove("error");
    message(status, "正在计算报价…");
  }
  results.setAttribute("aria-busy", "true");
  try {
    const { cartonCbm, unitsPerCarton, purchaseCost, quotes } = await request(`/products/${id}/quotes?${new URLSearchParams({ sku: code })}`);
    if (sequence !== state.quoteRequest) return;
    byId("quote-cbm").textContent = numbers.format(cartonCbm);
    byId("quote-units").textContent = numbers.format(unitsPerCarton);
    byId("quote-purchase").textContent = numbers.format(purchaseCost);
    const rows = document.createDocumentFragment();
    for (const quote of quotes) {
      const { market, amounts, rateInfo } = quote;
      const row = node("tr");
      const labels = [node("strong", market.name), node("span", market.platform, "muted")];
      if (market.exchangeRate !== null) {
        labels.push(node("span", `1 ${market.currency} = ${numbers.format(market.exchangeRate)} CNY · ${quoteRateSources[rateInfo.source]}`, "muted"));
      }
      if (rateInfo.source === "coinbase" && rateInfo.syncedAt) {
        const time = node("time", `最近成功同步 ${rateDates.format(rateInfo.syncedAt)}`, "muted");
        time.dateTime = new Date(rateInfo.syncedAt).toISOString();
        labels.push(time);
      }
      if (rateInfo.stale) labels.push(node("span", "汇率已过期", "quote-rate-warning"));
      rowHeading(row, ...labels);
      if (amounts) {
        const marketMoney = moneyFormats[market.decimals];
        const localToCny = (value) => `${moneyFormats[2].format(value * market.exchangeRate)} CNY`;
        const price = node("strong", marketMoney.format(amounts.price), "price-value");
        price.append(" ", node("small", market.currency));
        cell(row, price);
        cell(row, `${marketMoney.format(amounts.discountedPrice)} ${market.currency}`);
        cell(row, `${numbers.format(amounts.freightCny)} CNY`);
        cell(row, localToCny(amounts.totalLocal));
        cell(row, localToCny(amounts.platformFee));
        cell(row, localToCny(amounts.profit));
        cell(row, `${moneyFormats[2].format(amounts.actualMargin)}%`);
      } else {
        const actions = row.insertCell();
        actions.colSpan = 7;
        actions.className = "quote-setup";
        if (market.freightRate === null) {
          const edit = button("配置海运费", "edit-market", market.id);
          edit.append(icon("arrow"));
          actions.append(edit);
        }
        if (market.exchangeRate === null) {
          const link = node("a", `维护 ${market.currency} 汇率`, "button text-button");
          link.href = "#rates";
          link.append(icon("arrow"));
          actions.append(link);
        }
        if (market.fixedFeePending) actions.append(node("span", "固定成本待汇率折算", "muted"));
      }
      rows.append(row);
    }
    renderRows("quote-rows", rows);
    quoteExport.href = `/api/products/${id}/quotes.csv`;
    quoteExport.hidden = !quotes.length;
    byId("no-profiles").hidden = Boolean(quotes.length);
    byId("quote-table").hidden = !quotes.length;
    results.hidden = false;
    message(status);
  } catch (error) {
    if (sequence === state.quoteRequest) {
      status.classList.add("error");
      message(status, error.message);
    }
  } finally {
    if (sequence === state.quoteRequest) results.removeAttribute("aria-busy");
  }
}

function replaceSelectOptions(select, options, fallback = "") {
  const selected = select.value;
  select.replaceChildren(...options);
  select.value = options.some((option) => option.value === selected) ? selected : fallback;
}

function renderLineSKUs(line, selectSingle = false) {
  const productId = Number(line.querySelector('[name="productId"]').value);
  const item = state.products.find((product) => product.id === productId);
  const select = line.querySelector('[name="skuCode"]');
  replaceSelectOptions(select, [
    new Option(item ? "选择 SKU" : "先选择商品", ""),
    ...(item?.skus || []).map((sku) => {
      const option = skuOption(sku);
      option.dataset.unitsPerCarton = sku.unitsPerCarton;
      return option;
    }),
  ]);
  select.disabled = !item;
  if (selectSingle && item?.skus.length === 1) select.value = item.skus[0].code;
}

function renderLineCatalog(line, productId, skuCode) {
  const product = line.querySelector('[name="productId"]');
  replaceSelectOptions(product, [
    new Option("选择商品", ""),
    ...state.products.filter((item) => item.skus.length).map((item) => new Option(item.name, item.id)),
  ]);
  if (productId !== undefined) product.value = productId;
  renderLineSKUs(line);
  if (skuCode !== undefined) line.querySelector('[name="skuCode"]').value = skuCode;
}

function updateProfitLineControls() {
  const count = profitLines.children.length;
  byId("add-profit-line").disabled = count >= maxProfitLines;
  Array.from(profitLines.children).forEach((line, index) => {
    line.setAttribute("aria-label", `第 ${index + 1} 行 SKU`);
    const remove = line.querySelector("[data-remove-profit-line]");
    remove.hidden = count === 1;
    remove.setAttribute("aria-label", `移除第 ${index + 1} 行 SKU`);
  });
}

function addProfitLine() {
  const line = byId("profit-line-template").content.firstElementChild.cloneNode(true);
  renderLineCatalog(line);
  profitLines.append(line);
  updateProfitLineControls();
  return line;
}

function renderOrderProfit() {
  const hasSKUs = state.products.some((item) => item.skus.length);
  byId("order-profit-empty").hidden = hasSKUs;
  profitForm.hidden = !hasSKUs;
  if (!hasSKUs) return;
  replaceSelectOptions(profitForm.elements.currency, state.rates.map((rate) => new Option(rate.currency)), "CNY");
  replaceSelectOptions(profitForm.elements.marketId, [
    new Option("仅计采购成本", ""),
    ...state.markets.map((market) => new Option(`${market.name} / ${market.platform}`, market.id)),
  ]);
  if (!profitLines.children.length) addProfitLine();
  else for (const line of profitLines.children) renderLineCatalog(line);
}

function clearOrderProfitResult() {
  profitRequest++;
  calculateProfit.disabled = false;
  byId("profit-result").hidden = true;
  message(byId("profit-status"));
  for (const amount of profitLines.querySelectorAll("[data-profit-unit], [data-profit-subtotal]")) {
    amount.textContent = "—";
  }
}

function resetOrderProfit() {
  profitForm.reset();
  profitForm.elements.currency.value = "CNY";
  profitForm.elements.marketId.value = "";
  profitLines.replaceChildren();
  clearOrderProfitResult();
}

function showOrderProfit(result, currency) {
  const money = moneyFormats[2];
  byId("profit-received").textContent = money.format(result.receivedCny);
  byId("profit-cost").textContent = money.format(result.totalCostCny);
  byId("profit-amount").textContent = money.format(result.profitCny);
  byId("profit-total").classList.toggle("positive", result.profitCny > 0);
  byId("profit-total").classList.toggle("negative", result.profitCny < 0);
  const rate = byId("profit-rate");
  const source = quoteRateSources[result.rateInfo.source];
  const stale = result.rateInfo.stale;
  rate.classList.toggle("stale", stale);
  message(rate, currency === "CNY" ? "" :
    `1 ${currency} = ${numbers.format(result.exchangeRate)} CNY · ${source}${stale ? " · 汇率已过期" : ""}`);
  result.items.forEach((amounts, index) => {
    const line = profitLines.children[index];
    line.querySelector("[data-profit-unit]").textContent = `${numbers.format(amounts.unitCostCny)} CNY`;
    line.querySelector("[data-profit-subtotal]").textContent = `${money.format(amounts.subtotalCny)} CNY`;
  });
  byId("profit-result").hidden = false;
}

function purchaseNumber(id) {
  return `CG-${String(id).padStart(6, "0")}`;
}

function purchaseMoney(cents) {
  const amount = BigInt(cents);
  return `${moneyFormats[0].format(amount / 100n)}.${String(amount % 100n).padStart(2, "0")}`;
}

function purchaseStatus(element, text = "", error = false) {
  element.classList.toggle("error", error);
  message(element, text);
}

function resetPurchases() {
  purchaseState.listRequest++;
  purchaseState.editorRequest++;
  Object.assign(purchaseState, { offset: 0, filters: "", savedID: 0, order: null });
  purchaseFilters.reset();
  purchaseForm.reset();
  purchaseSkuDialog.close();
  purchaseForm.hidden = true;
  purchaseLines.replaceChildren();
  byId("purchase-rows").replaceChildren();
}

async function loadPurchaseOrders() {
  const sequence = ++purchaseState.listRequest;
  const status = byId("purchase-list-status");
  byId("purchase-table").hidden = true;
  byId("purchase-empty").hidden = true;
  byId("purchase-pages").hidden = true;
  purchaseStatus(status, "正在读取采购单…");
  const { offset, filters } = purchaseState;
  const query = new URLSearchParams(filters);
  query.set("offset", offset);
  try {
    const result = await request(`${purchaseListPath}?${query}`);
    if (sequence !== purchaseState.listRequest || state.view !== "purchase-orders" || workspace.hidden) return;
    if (!result.items.length && offset > 0) {
      purchaseState.offset = Math.max(0, offset - purchasesPerPage);
      return loadPurchaseOrders();
    }
    const rows = document.createDocumentFragment();
    for (const item of result.items) {
      const row = node("tr");
      const link = node("a", "查看 / 编辑", "button text-button");
      link.href = `#purchase-orders/${item.id}`;
      link.setAttribute("aria-label", `查看或编辑采购单 ${purchaseNumber(item.id)}`);
      rowHeading(row, node("span", purchaseNumber(item.id), "ledger-code"));
      cell(row, item.date);
      cell(row, item.supplier);
      cell(row, item.lineCount);
      cell(row, purchaseMoney(item.totalCents));
      cell(row, link);
      rows.append(row);
    }
    renderRows("purchase-rows", rows);
    byId("purchase-table").hidden = !result.items.length;
    byId("purchase-empty").hidden = Boolean(result.items.length);
    byId("purchase-empty-title").textContent = filters ? "没有符合条件的采购单" : "还没有采购单";
    byId("purchase-pages").hidden = !offset && !result.hasMore;
    byId("previous-purchases").disabled = !offset;
    byId("next-purchases").disabled = !result.hasMore;
    byId("purchase-page-label").textContent = `第 ${offset / purchasesPerPage + 1} 页`;
    purchaseStatus(status);
  } catch (error) {
    if (sequence === purchaseState.listRequest && state.view === "purchase-orders" && !workspace.hidden) {
      purchaseStatus(status, error.message, true);
    }
  }
}

function searchPurchases() {
  const query = new URLSearchParams();
  for (const name of ["q", "from", "to"]) {
    const value = purchaseFilters.elements[name].value.trim();
    if (value) query.set(name, value);
  }
  purchaseState.filters = query.toString();
  purchaseState.offset = 0;
  loadPurchaseOrders();
}

function localPurchaseDate() {
  const now = new Date();
  return [now.getFullYear(), now.getMonth() + 1, now.getDate()]
    .map((part) => String(part).padStart(2, "0")).join("-");
}

async function openPurchaseEditor(key) {
  const sequence = purchaseState.editorRequest;
  const status = byId("purchase-load-status");
  const isNew = key === "new";
  const exportLabels = byId("export-purchase-labels");
  exportLabels.hidden = true;
  purchaseForm.hidden = true;
  purchaseForm.reset();
  purchaseLines.replaceChildren();
  purchaseState.order = null;
  byId("purchase-fields").disabled = false;
  byId("purchase-editor-title").textContent = isNew ? "新建采购单" : `采购单 ${purchaseNumber(key)}`;
  purchaseStatus(byId("purchase-form-status"));
  purchaseStatus(status, "正在读取采购信息…");
  try {
    const [item, marks] = await Promise.all([isNew ? null : request(`${purchaseListPath}/${key}`), request(shippingMarksPath)]);
    if (sequence !== purchaseState.editorRequest) return;
    purchaseState.order = item;
    const select = purchaseForm.elements.shippingMarkId;
    const saved = item?.shippingMark;
    select.replaceChildren(new Option("不使用唛头", "0"));
    if (saved) select.add(new Option(`${saved.name}（单据已保存）`, "saved"));
    for (const mark of marks) {
      if (saved && saved.id === mark.id && saved.name === mark.name && saved.text === mark.text) continue;
      select.add(new Option(mark.name, mark.id));
    }
    select.value = saved ? "saved" : "0";
    if (item?.lines.length) {
      exportLabels.href = `/api${purchaseListPath}/${key}/labels.xlsx`;
      exportLabels.hidden = false;
    }
    purchaseForm.elements.date.value = item?.date || localPurchaseDate();
    fillForm(purchaseForm, item || {}, ["supplier", "notes"]);
    for (const line of item?.lines || []) purchaseLines.append(createPurchaseLine(line));
    updatePurchaseLineControls();
    purchaseForm.hidden = false;
    purchaseStatus(status, purchaseState.savedID === item?.id ? "采购单已保存" : "");
    purchaseState.savedID = 0;
  } catch (error) {
    if (sequence === purchaseState.editorRequest) purchaseStatus(status, error.message, true);
  }
}

function createPurchaseLine(entry) {
  const line = byId("purchase-line-template").content.firstElementChild.cloneNode(true);
  if (entry.number) {
    line.dataset.number = entry.number;
    line.dataset.productId = entry.productId || "";
    line.dataset.productName = entry.productName;
    line.dataset.skuCode = entry.skuCode;
    line.dataset.unitsPerCarton = entry.unitsPerCarton;
    line.querySelector(".purchase-catalog").remove();
    line.querySelector(".purchase-snapshot").hidden = false;
    line.querySelector("[data-purchase-product]").textContent = entry.productName;
    appendSKUCaption(line.querySelector("[data-purchase-sku]"), entry.skuCode, entry.skuName);
    line.querySelector('[name="quantity"]').value = entry.quantity;
    line.querySelector('[name="unitPrice"]').value = entry.unitPrice10000 / 10000;
  } else {
    line.querySelector(".purchase-snapshot").remove();
    renderLineCatalog(line, entry.productId, entry.skuCode);
    prefillPurchasePrice(line);
  }
  return line;
}

function purchaseLineRows() {
  return Array.from(purchaseLines.querySelectorAll(".purchase-line"));
}

function purchaseSkuMatcher(rows) {
  const used = new Map();
  for (const row of rows) {
    // Product IDs are numbers; only historical snapshots without an ID use the product name.
    const product = row.dataset.number
      ? Number(row.dataset.productId) || row.dataset.productName
      : Number(row.querySelector('[name="productId"]').value);
    const code = row.dataset.skuCode ?? row.querySelector('[name="skuCode"]').value;
    if (!code) continue;
    if (!used.has(product)) used.set(product, new Set());
    used.get(product).add(code);
  }
  return (id, name, code) => used.get(Number(id))?.has(code) || used.get(name)?.has(code) || false;
}

function updatePurchaseSkuChoices(rows) {
  const catalogs = purchaseLines.querySelectorAll(".purchase-catalog");
  if (!catalogs.length) return;
  const inOrder = purchaseSkuMatcher(rows);
  const fullProducts = new Set();
  for (const product of state.products) {
    if (product.skus.every((sku) => inOrder(product.id, product.name, sku.code))) fullProducts.add(String(product.id));
  }
  for (const catalog of catalogs) {
    const product = catalog.querySelector('[name="productId"]');
    for (const option of product.options) option.disabled = !option.selected && fullProducts.has(option.value);
    const name = product.selectedOptions[0].textContent;
    for (const option of catalog.querySelector('[name="skuCode"]').options) {
      option.disabled = !option.selected && inOrder(product.value, name, option.value);
    }
  }
}

function groupPurchaseLineRows(rows) {
  const entries = rows.map((row) => {
    if (row.dataset.number) return { row, id: row.dataset.productId, name: row.dataset.productName };
    const select = row.querySelector('[name="productId"]');
    return { row, id: select.value, name: select.value ? select.selectedOptions[0].textContent : "" };
  });
  const idsByName = new Map();
  for (const { id, name } of entries) {
    if (!id) continue;
    const knownID = idsByName.get(name);
    idsByName.set(name, knownID === undefined || knownID === id ? id : null);
  }

  const groups = new Map();
  for (const entry of entries) {
    const id = entry.id || idsByName.get(entry.name);
    const key = id ? `id:${id}` : `name:${entry.name}`;
    if (!groups.has(key)) groups.set(key, []);
    groups.get(key).push(entry);
  }

  const focus = document.activeElement;
  const wasFocused = purchaseLines.contains(focus);
  const fragment = document.createDocumentFragment();
  for (const group of groups.values()) {
    const name = group[0].name;
    const section = node("div", undefined, "purchase-product-group");
    if (name) section.append(node("h3", name, "purchase-product-title"));
    for (const entry of group) {
      const snapshotName = entry.row.querySelector("[data-purchase-product]");
      if (snapshotName) snapshotName.hidden = entry.name === name;
      section.append(entry.row);
    }
    fragment.append(section);
  }
  purchaseLines.replaceChildren(fragment);
  if (wasFocused) focus.focus({ preventScroll: true });
}

function updatePurchaseCatalog() {
  const rows = purchaseLineRows();
  for (const line of rows) {
    if (!line.dataset.number) renderLineCatalog(line);
  }
  updatePurchaseLineControls();
  if (purchaseSkuDialog.open) renderPurchaseSkuOptions();
}

function updatePurchaseLineControls() {
  groupPurchaseLineRows(purchaseLineRows());
  const rows = purchaseLineRows();
  const count = rows.length;
  const hasCatalog = state.products.some((item) => item.skus.length);
  byId("add-purchase-line").disabled = !hasCatalog || count >= maxPurchaseLines;
  byId("purchase-line-count").textContent = `${count} / ${maxPurchaseLines}`;
  byId("purchase-lines-empty").hidden = !hasCatalog || count > 0;
  byId("save-purchase").disabled = !count;
  byId("purchase-catalog-empty").hidden = hasCatalog || count > 0;
  rows.forEach((line, index) => {
    line.setAttribute("aria-label", `第 ${index + 1} 行 SKU`);
    const remove = line.querySelector("[data-remove-purchase]");
    remove.hidden = count === 1 && !hasCatalog;
    remove.setAttribute("aria-label", `移除第 ${index + 1} 行 SKU`);
  });
  updatePurchaseSkuChoices(rows);
  updatePurchaseTotal();
}

function updatePurchaseTotal() {
  let total = 0n;
  let cartons = 0;
  let packingKnown = true;
  for (const line of purchaseLineRows()) {
    const quantity = line.querySelector('[name="quantity"]');
    const perCarton = Number(line.dataset.unitsPerCarton ?? line.querySelector('[name="skuCode"]')?.selectedOptions[0]?.dataset.unitsPerCarton);
    const count = perCarton > 0 && quantity.validity.valid ? Math.ceil(quantity.valueAsNumber / perCarton) : 0;
    line.querySelector("[data-purchase-cartons]").textContent = perCarton > 0
      ? `${perCarton} 件/箱 · ${count || "—"} 箱` : "装箱数待确认";
    cartons += count;
    if (!count) packingKnown = false;
    const price = line.querySelector('[name="unitPrice"]');
    const subtotal = line.querySelector("[data-purchase-subtotal]");
    if (!quantity.validity.valid || !price.validity.valid) {
      subtotal.textContent = "—";
      continue;
    }
    const units = BigInt(Math.round(price.valueAsNumber * 10000));
    const cents = (BigInt(quantity.valueAsNumber) * units + 50n) / 100n;
    total += cents;
    subtotal.textContent = purchaseMoney(cents);
  }
  byId("purchase-total").textContent = purchaseMoney(total);
  byId("purchase-cartons").textContent = packingKnown ? `合计 ${numbers.format(cartons)} 箱` : "总箱数待确认";
}

function prefillPurchasePrice(line) {
  const id = Number(line.querySelector('[name="productId"]').value);
  const code = line.querySelector('[name="skuCode"]').value;
  const sku = state.products.find((item) => item.id === id)?.skus.find((item) => item.code === code);
  line.querySelector('[name="unitPrice"]').value = sku ? Math.round(sku.cost * 10000) / 10000 : "";
}

function purchaseOptionKey(input) {
  return `${input.closest("fieldset").dataset.productId}:${input.value}`;
}

function pendingPurchaseSkuOptions() {
  return purchaseSkuOptions.querySelectorAll("input:enabled:checked");
}

function renderPurchaseSkuOptions() {
  const selected = new Set(Array.from(pendingPurchaseSkuOptions(), purchaseOptionKey));
  const inOrder = purchaseSkuMatcher(purchaseLineRows());
  const groups = document.createDocumentFragment();
  for (const product of state.products) {
    if (!product.skus.length) continue;
    const group = node("fieldset");
    group.dataset.productId = product.id;
    group.append(node("legend", product.name));
    for (const sku of product.skus) {
      const key = `${product.id}:${sku.code}`;
      const option = node("label", undefined, "purchase-check");
      const input = node("input");
      input.type = "checkbox";
      input.value = sku.code;
      input.disabled = inOrder(product.id, product.name, sku.code);
      input.checked = input.disabled || selected.has(key);
      const caption = node("span");
      appendSKUCaption(caption, sku.code, sku.name);
      option.append(input, caption);
      if (input.disabled) option.append(node("small", "已在单中"));
      group.append(option);
    }
    groups.append(group);
  }
  purchaseSkuOptions.replaceChildren(groups);
  filterPurchaseSkuOptions();
}

function filterPurchaseSkuOptions() {
  const query = byId("purchase-sku-search").value.trim().toLowerCase();
  let matches = 0;
  for (const group of purchaseSkuOptions.children) {
    const productMatches = group.firstElementChild.textContent.toLowerCase().includes(query);
    let visible = 0;
    for (const label of group.querySelectorAll("label")) {
      label.hidden = !productMatches && !label.textContent.toLowerCase().includes(query);
      if (!label.hidden) visible++;
    }
    group.hidden = !visible;
    matches += visible;
  }
  byId("purchase-sku-no-results").hidden = matches > 0;
  updatePurchaseSkuSelection();
}

function visiblePurchaseSkuOptions() {
  return purchaseSkuOptions.querySelectorAll("label:not([hidden]) input:enabled");
}

function updatePurchaseSkuSelection() {
  const visible = visiblePurchaseSkuOptions();
  const visibleChecked = purchaseSkuOptions.querySelectorAll("label:not([hidden]) input:enabled:checked").length;
  const all = byId("purchase-sku-all");
  all.disabled = !visible.length;
  all.checked = visible.length > 0 && visibleChecked === visible.length;
  all.indeterminate = visibleChecked > 0 && visibleChecked < visible.length;

  const count = pendingPurchaseSkuOptions().length;
  const capacity = maxPurchaseLines - purchaseLineRows().length;
  const status = byId("purchase-sku-count");
  status.classList.toggle("error", count > capacity);
  status.textContent = count > capacity ? `超出 ${count - capacity} 项，请减少勾选` : `待添加 ${count} 项，最多可添加 ${capacity} 项`;
  byId("confirm-purchase-skus").disabled = !count || count > capacity;
}

async function savePurchase(event) {
  event.preventDefault();
  const fields = byId("purchase-fields");
  const rows = purchaseLineRows();
  if (fields.disabled || !rows.length) return;
  const sequence = purchaseState.editorRequest;
  const item = purchaseState.order;
  const status = byId("purchase-form-status");
  const lines = rows.map((line) => {
    const quantity = line.querySelector('[name="quantity"]').valueAsNumber;
    const unitPrice10000 = Math.round(line.querySelector('[name="unitPrice"]').valueAsNumber * 10000);
    if (line.dataset.number) return { number: Number(line.dataset.number), quantity, unitPrice10000 };
    return {
      productId: Number(line.querySelector('[name="productId"]').value),
      skuCode: line.querySelector('[name="skuCode"]').value,
      quantity, unitPrice10000,
    };
  });
  const { date, supplier, notes } = purchaseForm.elements;
  const body = { date: date.value, supplier: supplier.value, notes: notes.value, revision: item?.revision || 0, lines };
  const selectedMark = purchaseForm.elements.shippingMarkId.value;
  if (selectedMark !== "saved" && (selectedMark !== "0" || item?.shippingMark)) body.shippingMarkId = Number(selectedMark);
  fields.disabled = true;
  purchaseStatus(status, "正在保存采购单…");
  try {
    const result = await request(item ? `${purchaseListPath}/${item.id}` : purchaseListPath, { method: item ? "PUT" : "POST", body });
    if (sequence !== purchaseState.editorRequest) return;
    purchaseState.savedID = result.id;
    const hash = `#purchase-orders/${result.id}`;
    if (hash === location.hash) navigate();
    else location.hash = hash;
  } catch (error) {
    if (sequence === purchaseState.editorRequest) purchaseStatus(status, error.message, true);
  } finally {
    if (sequence === purchaseState.editorRequest) fields.disabled = false;
  }
}

function clearSKULabelImages() {
  for (const link of skuLabelOutput.querySelectorAll("a[download]")) URL.revokeObjectURL(link.href);
  skuLabelOutput.replaceChildren();
  skuLabelOutput.removeAttribute("data-ready");
  printSKULabels.disabled = true;
}

function clearSKULabels() {
  skuLabelRequest++;
  skuLabelProduct = undefined;
  skuLabelSelection.replaceChildren();
  clearSKULabelImages();
  byId("sku-label-controls").hidden = true;
  message(byId("sku-label-product"));
  message(byId("sku-label-status"));
}

async function openSKULabels(id) {
  const sequence = skuLabelRequest;
  byId("sku-label-back").href = `#products/${id}/edit`;
  const status = byId("sku-label-status");
  status.classList.remove("error");
  message(status, "正在读取商品 SKU…");
  try {
    await productMutation;
    if (sequence !== skuLabelRequest) return;
    const item = await request(`/products/${id}`);
    if (sequence !== skuLabelRequest) return;
    message(byId("sku-label-product"), item.name);
    if (!item.skus.length) {
      message(status, "该商品还没有可打印的 SKU。");
      return;
    }
    skuLabelProduct = item;
    skuLabelSelection.replaceChildren(new Option(`全部 SKU（${item.skus.length}）`, ""), ...item.skus.map(skuOption));
    byId("sku-label-controls").hidden = false;
    renderSKULabels();
  } catch (error) {
    if (sequence !== skuLabelRequest) return;
    status.classList.add("error");
    message(status, error.message);
  }
}

function wrapSKULabelText(context, value, maxWidth) {
  const text = value.replace(/[\r\n\t]+/g, " ");
  const characters = skuLabelGraphemes ? Array.from(skuLabelGraphemes.segment(text), ({ segment }) => segment) : Array.from(text);
  const lines = [];
  let line = "";
  for (const character of characters) {
    if (line && context.measureText(line + character).width > maxWidth) {
      lines.push(line);
      line = "";
    }
    line += character;
  }
  lines.push(line);
  return lines;
}

function measureSKULabelText(context, value, font, maxWidth) {
  context.font = font;
  return wrapSKULabelText(context, value, maxWidth).map((text) => {
    const metrics = context.measureText(text);
    return {
      text, font,
      ascent: Math.ceil(Math.max(0, metrics.actualBoundingBoxAscent)),
      descent: Math.ceil(Math.max(0, metrics.actualBoundingBoxDescent)),
    };
  });
}

function fitSKULabel(context, sku, fontFamily) {
  const maxWidth = context.canvas.width - 24;
  const availableHeight = context.canvas.height - 12;
  const lineGap = 4;
  for (let fontSize = 26; fontSize >= 12; fontSize -= 2) {
    const lines = [
      ...measureSKULabelText(context, sku.code, `600 ${fontSize}px ${fontFamily}`, maxWidth),
      ...measureSKULabelText(context, sku.name, `400 ${Math.max(12, fontSize - 4)}px ${fontFamily}`, maxWidth),
    ];
    const textHeight = lines.reduce((height, line) => height + line.ascent + line.descent + lineGap, 0) - lineGap;
    if (availableHeight - textHeight >= 256) {
      const qrSize = Math.min(420, availableHeight - textHeight);
      const qrTop = Math.floor((context.canvas.height - qrSize - textHeight) / 2);
      return { lines, lineGap, qrSize, qrTop };
    }
  }
  throw new Error("标签文字无法排版");
}

async function createSKULabelPNG(sku, fontFamily) {
  const canvas = node("canvas");
  canvas.width = 472;
  canvas.height = 472;
  const context = canvas.getContext("2d");
  context.textAlign = "center";
  context.direction = "ltr";
  const { lines, lineGap, qrSize, qrTop } = fitSKULabel(context, sku, fontFamily);
  const qr = new Image();
  qr.src = `/api/sku-label-qr?${new URLSearchParams({ code: sku.code, size: qrSize })}`;
  await qr.decode();

  context.fillStyle = "#fff";
  context.fillRect(0, 0, canvas.width, canvas.height);
  context.drawImage(qr, Math.floor((canvas.width - qrSize) / 2), qrTop);
  context.fillStyle = "#000";
  let top = qrTop + qrSize;
  for (const line of lines) {
    context.font = line.font;
    context.fillText(line.text, canvas.width / 2, top + line.ascent);
    top += line.ascent + line.descent + lineGap;
  }
  return new Promise((resolve, reject) => {
    canvas.toBlob((blob) => {
      if (blob) resolve(blob);
      else reject(new Error("无法生成标签图片"));
    }, "image/png");
  });
}

async function renderSKULabels() {
  if (!skuLabelProduct) return;
  const sequence = ++skuLabelRequest;
  const selected = skuLabelSelection.value;
  const skus = selected ? skuLabelProduct.skus.filter((sku) => sku.code === selected) : skuLabelProduct.skus;
  const status = byId("sku-label-status");
  const fontFamily = getComputedStyle(skuLabelOutput).fontFamily;
  clearSKULabelImages();
  status.classList.remove("error");
  message(status, "正在生成标签图片…");
  try {
    for (let index = 0; index < skus.length; index += skuLabelsPerPage) {
      const batch = skus.slice(index, index + skuLabelsPerPage);
      const blobs = await Promise.all(batch.map((sku) => createSKULabelPNG(sku, fontFamily)));
      if (sequence !== skuLabelRequest) return;
      const page = node("div", undefined, "sku-label-page");
      for (const [position, sku] of batch.entries()) {
        const source = URL.createObjectURL(blobs[position]);
        const image = node("img");
        image.alt = `SKU ${sku.code} · ${sku.name}`;
        image.src = source;
        const download = node("a", "下载 PNG", "button secondary sku-label-screen");
        const filename = Array.from(sku.code.replace(/[<>:"/\\|?*\p{Cc}]/gu, "_")).slice(0, 48).join("");
        download.href = source;
        download.download = `SKU-${filename}.png`;
        download.setAttribute("aria-label", `下载 SKU ${sku.code} 标签 PNG`);
        const card = node("div", undefined, "sku-label-card");
        card.append(image, download);
        page.append(card);
      }
      skuLabelOutput.append(page);
    }
    await Promise.all(Array.from(skuLabelOutput.querySelectorAll("img"), (image) => image.decode()));
    if (sequence !== skuLabelRequest) return;
    skuLabelOutput.setAttribute("data-ready", "");
    printSKULabels.disabled = false;
    message(status);
  } catch {
    if (sequence !== skuLabelRequest) return;
    clearSKULabelImages();
    status.classList.add("error");
    message(status, "标签图片生成失败，请重新打开标签预览。");
  }
}

skuLabelSelection.addEventListener("change", renderSKULabels);
printSKULabels.addEventListener("click", () => window.print());

function prepareProduct(item, draft) {
  cancelSKUDrag();
  const labels = byId("open-sku-labels");
  labels.hidden = !item?.skus.length;
  if (item) labels.href = `#products/${item.id}/labels`;
  productForm.reset();
  clearImages();
  for (const block of [...skuTable.tBodies]) block.remove();
  message(byId("product-error"));
  byId("sku-sort-status").textContent = "";
  byId("delete-product").hidden = !item;
  const categories = productForm.elements.categoryId;
  categories.replaceChildren(new Option("未分类", 0), ...state.categories.map((entry) => new Option(entry.name, entry.id)));
  categories.value = item?.categoryId || 0;
  fillForm(productForm, item || {}, ["name", "description"]);
  mountLogistics(byId("spu-logistics"), item?.logistics, true);
  if (draft) {
    restoreDraftFields(byId("spu-logistics"), "[data-logistics]", draft.logistics);
    restoreDraftImage(coverUpload, draft.cover);
    for (const sku of draft.skus) {
      const block = addSKU();
      restoreDraftFields(block, "[data-sku], [data-logistics]", sku.fields);
      restoreDraftImage(block.querySelector("[data-image-upload]"), sku.image);
    }
  } else {
    const coverId = item?.images[0];
    if (coverId) setProductImage(coverUpload, { id: coverId, url: `/api/images/${coverId}` });
    for (const entry of item?.skus || [{}]) addSKU(entry);
  }
}

function prepareShippingMark(item) {
  shippingMarkState.editing = item || null;
  fillForm(shippingMarkForm, item || {}, ["name", "text"]);
  byId("shipping-mark-dialog-title").textContent = item ? "编辑唛头" : "添加唛头";
  byId("delete-shipping-mark").hidden = !item;
  message(byId("shipping-mark-error"));
  return shippingMarkForm.elements.name;
}

function prepareCategory(item) {
  state.categoryId = item?.id || 0;
  categoryForm.reset();
  message(byId("category-error"));
  byId("category-dialog-title").textContent = item ? "编辑分类" : "添加分类";
  fillForm(categoryForm, item || {}, ["name"]);
  const inUse = Boolean(item && state.products.some((product) => product.categoryId === item.id));
  const remove = byId("delete-category");
  remove.hidden = !item;
  remove.disabled = inUse;
  byId("category-in-use").hidden = !inUse;
}

function singleLineNote(value) {
  return value.replace(/\r\n?|\n/g, " ");
}

function fillSKUNote(field, value) {
  field.defaultValue = value;
  field.value = singleLineNote(value);
}

function readSKUNote(field) {
  const original = field.defaultValue;
  return field.value === singleLineNote(original) ? original : field.value;
}

function addSKU(entry = {}) {
  if (skuTable.tBodies.length >= 100) return;
  const block = byId("sku-template").content.firstElementChild.cloneNode(true);
  for (const field of block.querySelectorAll("[data-sku]")) {
    const value = entry[field.dataset.sku] ?? "";
    if (field.dataset.sku === "notes") {
      fillSKUNote(field, value);
    } else {
      field.value = value;
    }
  }
  mountLogistics(block.querySelector("[data-sku-logistics]"), entry.overrides, false);
  const upload = block.querySelector("[data-image-upload]");
  mountImageUpload(upload);
  if (entry.imageId) {
    setProductImage(upload, { id: entry.imageId, url: `/api/images/${entry.imageId}` });
  }
  skuTable.append(block);
  updateSKULabels();
  return block;
}

function updateSKULabels() {
  const blocks = Array.from(skuTable.tBodies);
  const sortable = blocks.length > 1;
  const headers = skuTable.tHead.rows[0].cells;
  headers[0].hidden = !sortable;
  blocks.forEach((block, index) => {
    const number = index + 1;
    const overrides = block.querySelector(".sku-overrides");
    const toggle = block.querySelector("[data-toggle-sku-overrides]");
    const remove = block.querySelector("[data-remove-sku]");
    const handle = block.querySelector(".sku-sort-handle");
    overrides.id = `sku-overrides-${number}`;
    toggle.setAttribute("aria-controls", overrides.id);
    toggle.setAttribute("aria-label", `SKU ${number} 物流覆盖`);
    remove.setAttribute("aria-label", `移除 SKU ${number}`);
    remove.hidden = handle.closest(".sku-sort-cell").hidden = !sortable;
    overrides.cells[0].colSpan = sortable ? headers.length : headers.length - 1;
    handle.setAttribute("aria-label", `调整第 ${number} 个 SKU 的顺序`);
  });
  byId("add-sku").disabled = blocks.length >= 100;
  byId("sku-sort-help").hidden = !sortable;
}

function moveSKU(block, before) {
  skuTable.insertBefore(block, before);
  updateSKULabels();
  markProductDraftDirty();
  const position = Array.from(skuTable.tBodies).indexOf(block) + 1;
  byId("sku-sort-status").textContent = `已将 SKU 移到第 ${position} 项，共 ${skuTable.tBodies.length} 项。`;
}

function skuDropAnchor(block, x, y) {
  const bounds = skuTable.getBoundingClientRect();
  if (x < bounds.left || x > bounds.right || y < bounds.top || y > bounds.bottom) return;
  for (const candidate of skuTable.tBodies) {
    if (candidate === block) continue;
    const { top, height } = candidate.getBoundingClientRect();
    if (y < top + height / 2) return candidate === block.nextElementSibling ? undefined : candidate;
  }
  if (block.nextElementSibling) return null;
}

function updateSKUDrag() {
  const { block, x, y } = skuDrag;
  const bounds = skuTable.getBoundingClientRect();
  if (x >= bounds.left && x <= bounds.right) {
    const edge = 64;
    const distance = Math.min(0, y - edge) + Math.max(0, y - (window.innerHeight - edge));
    if (distance) window.scrollBy(0, distance / 4);
  }
  const anchor = skuDropAnchor(block, x, y);
  if (anchor !== skuDrag.anchor) {
    skuDrag.marker?.classList.remove("sku-drop-before", "sku-drop-after");
    skuDrag.anchor = anchor;
    skuDrag.marker = anchor === null ? skuTable.lastElementChild : anchor;
    skuDrag.marker?.classList.add(anchor ? "sku-drop-before" : "sku-drop-after");
  }
  skuDrag.frame = requestAnimationFrame(updateSKUDrag);
}

function cancelSKUDrag() {
  if (!skuDrag) return;
  const { block, pointerId, frame, marker } = skuDrag;
  skuDrag = undefined;
  cancelAnimationFrame(frame);
  block.classList.remove("sku-dragging");
  marker?.classList.remove("sku-drop-before", "sku-drop-after");
  if (skuTable.hasPointerCapture(pointerId)) skuTable.releasePointerCapture(pointerId);
}

function setSKUOverridesOpen(block, open) {
  block.querySelector(".sku-overrides").hidden = !open;
  block.querySelector("[data-toggle-sku-overrides]").setAttribute("aria-expanded", String(open));
}

function clearImages() {
  for (const upload of productForm.querySelectorAll("[data-image-upload]")) {
    setProductImage(upload);
  }
}

function setProductImage(upload, image = null) {
  const previous = state.productImages.get(upload);
  if (previous?.file) URL.revokeObjectURL(previous.url);
  if (image) state.productImages.set(upload, image);
  else state.productImages.delete(upload);
  byId("product-upload-size").textContent = `本次新图片 ${uploadSizeFormat.format(productImageBytes() / uploadUnits)} / 48 MiB`;

  const label = upload.dataset.imageUpload;
  const tile = upload.querySelector(".image-upload-tile");
  const picker = upload.querySelector(".image-dropzone");
  const preview = upload.querySelector("[data-image-preview]");
  if (image) preview.src = image.url;
  else preview.removeAttribute("src");
  preview.hidden = !image;
  upload.querySelector("[data-image-prompt]").hidden = Boolean(image);
  upload.querySelector("[data-image-replace]").hidden = !image;
  upload.querySelector("[data-remove-image]").hidden = !image;
  const action = `${image ? "更换" : "添加"}${label}`;
  picker.setAttribute("aria-label", `点击或拖入图片以${action}`);
  picker.title = `${action}（JPG、PNG、GIF、WebP，最大 5 MB）`;
  tile.classList.remove("is-dragging");
  message(upload.querySelector("[data-image-filename]"), image?.file?.name);
  message(upload.querySelector("[data-image-error]"));
}

function isFileDrag(event) {
  const transfer = event.dataTransfer;
  return transfer && (transfer.files.length > 0 || Array.from(transfer.types).includes("Files"));
}

function mountImageUpload(upload) {
  upload.append(byId("image-upload-template").content.cloneNode(true));
  const tile = upload.querySelector(".image-upload-tile");
  const input = upload.querySelector("input");
  const picker = upload.querySelector(".image-dropzone");
  const remove = upload.querySelector("[data-remove-image]");
  remove.setAttribute("aria-label", `移除${upload.dataset.imageUpload}`);
  setProductImage(upload);

  picker.addEventListener("click", () => input.click());
  input.addEventListener("change", () => {
    const files = Array.from(input.files);
    input.value = "";
    if (files.length) selectProductImage(upload, files);
  });
  remove.addEventListener("click", () => {
    setProductImage(upload);
    markProductDraftDirty();
    picker.focus();
  });
  for (const type of ["dragenter", "dragover"]) {
    tile.addEventListener(type, (event) => {
      if (!isFileDrag(event)) return;
      event.preventDefault();
      event.dataTransfer.dropEffect = picker.disabled ? "none" : "copy";
      tile.classList.toggle("is-dragging", !picker.disabled);
    });
  }
  tile.addEventListener("dragleave", (event) => {
    if (!tile.contains(event.relatedTarget)) tile.classList.remove("is-dragging");
  });
  tile.addEventListener("drop", (event) => {
    tile.classList.remove("is-dragging");
    if (!isFileDrag(event)) return;
    event.preventDefault();
    selectProductImage(upload, event.dataTransfer.files);
  });
}

function selectProductImage(upload, files) {
  if (productForm.dataset.busy) return;
  const [file] = files;
  const error = files.length === 1 ? imageError(file) || (
    productImageBytes(upload) + file.size > maxProductImageBytes ? "本次新图片总量最多 48 MiB，请先移除其他图片" : ""
  ) :
    files.length ? "每次只能添加一张图片" : "请拖入一张图片文件";
  if (error) {
    message(upload.querySelector("[data-image-error]"), error);
    return;
  }
  setProductImage(upload, { file, url: URL.createObjectURL(file) });
  markProductDraftDirty();
}

const uploadSizeFormat = new Intl.NumberFormat("zh-CN", { maximumFractionDigits: 2 });

function productImageBytes(except) {
  let bytes = 0;
  for (const [upload, image] of state.productImages) {
    if (upload !== except) bytes += image.file?.size ?? 0;
  }
  return bytes;
}

function prepareMarket(profile) {
  state.marketId = profile?.id || 0;
  marketForm.reset();
  message(byId("market-error"));
  byId("market-dialog-title").textContent = profile ? "编辑市场平台" : "添加市场平台";
  byId("delete-market").hidden = !profile;
  marketForm.elements.currency.replaceChildren(new Option("请选择币种", ""),
    ...state.rates.map((rate) => new Option(rate.currency, rate.currency)));
  fillForm(marketForm, profile || { decimals: 2, feePercent: 0, discountPercent: 0, fixedFee: 0, margin: 0 },
    ["name", "platform", "currency", "freightRate", "feePercent", "discountPercent", "fixedFee", "margin", "decimals"]);
  if (profile?.fixedFeePending) marketForm.elements.fixedFee.value = "";
}

function prepareRate(rate) {
  rateForm.reset();
  message(byId("rate-error"));
  byId("rate-dialog-title").textContent = rate ? `编辑 ${rate.currency} 汇率` : "添加币种";
  fillForm(rateForm, rate || {}, ["currency", "manualRate"]);
  rateForm.elements.currency.readOnly = Boolean(rate);
  rateForm.elements.autoSync.checked = rate?.autoSync ?? true;
  return rate ? rateForm.elements.manualRate : rateForm.elements.currency;
}

function fillForm(form, values, names) {
  for (const name of names) form.elements.namedItem(name).value = values[name] ?? "";
}

function mountLogistics(container, values = {}, required) {
  const layout = byId("logistics-template").content.cloneNode(true);
  for (const field of layout.querySelectorAll("[data-logistics]")) {
    const [key, dimension] = field.dataset.logistics.split(".");
    field.value = (dimension ? values[key]?.[dimension] : values[key]) ?? "";
    field.required = required;
  }
  container.replaceChildren(layout);
}

function readLogistics(container) {
  const values = {};
  const reject = (field, text) => {
    const block = field.closest(".sku-block");
    if (block) setSKUOverridesOpen(block, true);
    field.focus();
    throw new Error(text);
  };
  for (const field of container.querySelectorAll("[data-logistics]")) {
    if (!field.value) continue;
    if (field.valueAsNumber <= 0) reject(field, "重量、尺寸和装箱数须大于零");
    const [key, dimension] = field.dataset.logistics.split(".");
    if (dimension) (values[key] ??= {})[dimension] = field.valueAsNumber;
    else values[key] = field.valueAsNumber;
  }
  for (const field of container.querySelectorAll("[data-logistics]")) {
    const [key, dimension] = field.dataset.logistics.split(".");
    if (dimension && values[key] && !field.value) {
      const label = field.closest("fieldset").querySelector("legend").textContent;
      reject(field, `请填写「${label}」的长、宽、高`);
    }
  }
  return values;
}

function productPayload() {
  if (productImageBytes() > maxProductImageBytes) throw new Error("本次新图片总量最多 48 MiB，请移除部分图片");
  const fields = productForm.elements;
  const payload = new FormData();
  const cover = state.productImages.get(coverUpload);
  const skus = Array.from(skuTable.tBodies, (block, index) => {
    const image = state.productImages.get(block.querySelector("[data-image-upload]"));
    const entry = {
      imageId: image?.id ?? 0,
      overrides: readLogistics(block.querySelector("[data-sku-logistics]")),
    };
    for (const field of block.querySelectorAll("[data-sku]")) {
      const key = field.dataset.sku;
      if (key === "notes") entry.notes = readSKUNote(field);
      else entry[key] = field.type === "number" ? field.valueAsNumber : field.value;
    }
    if (image?.file) payload.append(`sku-image-${index}`, image.file);
    return entry;
  });
  payload.append("product", JSON.stringify({
    name: fields.name.value, categoryId: Number(fields.categoryId.value), description: fields.description.value,
    logistics: readLogistics(byId("spu-logistics")), skus, revision: productEditor.revision,
    images: cover?.id ? [cover.id] : [],
  }));
  if (cover?.file) payload.append("images", cover.file);
  return payload;
}

function marketPayload() {
  const fields = marketForm.elements;
  return {
    name: fields.name.value, platform: fields.platform.value, currency: fields.currency.value,
    freightRate: fields.freightRate.valueAsNumber,
    feePercent: fields.feePercent.valueAsNumber,
    discountPercent: fields.discountPercent.valueAsNumber,
    fixedFee: fields.fixedFee.valueAsNumber, margin: fields.margin.valueAsNumber, decimals: Number(fields.decimals.value),
  };
}

function openDraftDatabase() {
  return draftDatabase ??= new Promise((resolve, reject) => {
    const request = indexedDB.open("farshore", 1);
    request.onupgradeneeded = () => request.result.createObjectStore("dialogDrafts");
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error);
  });
}

async function draftRequest(method, key, value) {
  const database = await openDraftDatabase();
  return new Promise((resolve, reject) => {
    const transaction = database.transaction("dialogDrafts", method === "get" ? "readonly" : "readwrite");
    const store = transaction.objectStore("dialogDrafts");
    const request = method === "put" ? store.put(value, key) : store[method](key);
    transaction.oncomplete = () => resolve(request.result);
    transaction.onabort = () => reject(transaction.error);
  });
}

function draftFieldKey(field) {
  return field.name || field.dataset.sku || field.dataset.logistics;
}

function readDraftFields(container, selector) {
  return Object.fromEntries(Array.from(container.querySelectorAll(selector), (field) => [
    draftFieldKey(field), field.dataset.sku === "notes" ? readSKUNote(field) :
      field.type === "checkbox" ? field.checked : field.value,
  ]));
}

function restoreDraftFields(container, selector, values) {
  if (!values) return;
  for (const field of container.querySelectorAll(selector)) {
    const value = values[draftFieldKey(field)];
    if (value === undefined || field.readOnly) continue;
    if (field.dataset.sku === "notes") {
      fillSKUNote(field, value);
    } else if (field.type === "checkbox") field.checked = value;
    else if (!field.options || Array.from(field.options).some((option) => option.value === value)) field.value = value;
  }
}

function readDraftImage(upload) {
  const image = state.productImages.get(upload);
  if (image?.file) return { file: image.file };
  return image ? { id: image.id } : null;
}

function restoreDraftImage(upload, image) {
  if (!image) return;
  const url = image.file ? URL.createObjectURL(image.file) : `/api/images/${image.id}`;
  setProductImage(upload, { ...image, url });
}

function readProductDraft() {
  return {
    revision: productEditor.revision,
    fields: readDraftFields(productForm, "[name]"),
    cover: readDraftImage(coverUpload),
    logistics: readDraftFields(byId("spu-logistics"), "[data-logistics]"),
    skus: Array.from(skuTable.tBodies, (block) => ({
      fields: readDraftFields(block, "[data-sku], [data-logistics]"),
      image: readDraftImage(block.querySelector("[data-image-upload]")),
    })),
  };
}

async function openProductEditor(hash, id, fromPricing) {
  const returnHref = fromPricing ? "#pricing" : "#products";
  const key = `product-dialog:${id || "new"}`;
  const editor = { hash, id, returnHref, key, draftKey: key, backupKey: `${key}:conflict`, timer: null };
  productEditor = editor;
  const back = byId("product-back");
  back.href = byId("product-cancel").href = returnHref;
  back.querySelector("span").textContent = fromPricing ? "返回商品定价" : "返回商品档案";
  byId("product-editor-title").textContent = id ? "编辑商品" : "新建商品";
  const status = byId("product-editor-status");
  status.classList.remove("error");
  message(status, "正在加载商品表单…");
  productForm.hidden = true;

  await productMutation;
  try {
    const [item, categories, draft, backup] = await Promise.all([
      id ? request(`/products/${id}`).catch((error) => { if (error.status !== 404) throw error; }) : null,
      request("/categories"), loadDraft(editor.key), id ? loadDraft(editor.backupKey) : undefined,
    ]);
    if (editor !== productEditor) return;
    state.categories = categories.sort(categorySort);
    editor.item = item;
    editor.backup = backup;
    editor.deleted = Boolean(id && !item);
    if (editor.deleted && !draft && !backup) throw new Error("找不到该商品，可能已被删除。");
    if (editor.deleted && !draft) editor.draftKey = editor.backupKey;
    showProductVersion(editor, draft ?? (editor.deleted ? backup : undefined));
  } catch (error) {
    if (editor !== productEditor) return;
    status.classList.add("error");
    message(status, error.message);
  }
}

function showProductVersion(editor, draft) {
  editor.revision = draft ? (draft.revision ?? 0) : (editor.item?.revision ?? 0);
  editor.conflict = Boolean(editor.id && editor.revision !== editor.item?.revision);
  prepareProduct(editor.item, draft);
  restoreDraftFields(productForm, "[name]", draft?.fields);
  message(byId("product-editor-status"));
  productForm.hidden = false;
  renderProductConflict(editor);
}

function renderProductConflict(editor) {
  const showingBackup = editor.draftKey === editor.backupKey;
  byId("product-conflict").hidden = !editor.conflict && !editor.deleted && !editor.backup;
  byId("load-latest-product").hidden = editor.deleted || (!editor.conflict && !showingBackup);
  byId("view-conflict-draft").hidden = !editor.backup || showingBackup;
  byId("product-conflict-message").textContent = editor.deleted ? "服务器上的商品已删除，可在这里查看本地草稿。" :
    showingBackup ? "正在查看保留的草稿。请将需要的修改应用到最新版本。" :
      editor.conflict ? "服务器上的商品已更新。载入最新版本时会保留当前草稿。" : "有一份因版本冲突保留的草稿。";
}

function loadDraft(key) {
  return unsavedDrafts.has(key) ? unsavedDrafts.get(key) : draftRequest("get", key).catch(() => undefined);
}

function markProductDraftDirty() {
  const editor = productEditor;
  if (!editor || productForm.hidden) return;
  clearTimeout(editor.timer);
  editor.timer = setTimeout(flushProductDraft, 300);
}

function flushProductDraft() {
  const editor = productEditor;
  if (!editor || editor.timer === null) return;
  clearTimeout(editor.timer);
  editor.timer = null;
  writeProductDraft(editor.draftKey, readProductDraft());
}

async function writeProductDraft(key, value) {
  // Keep the latest value available while IndexedDB commits, including on immediate re-entry.
  unsavedDrafts.set(key, value);
  try {
    await draftRequest(value === undefined ? "delete" : "put", key, value);
    if (unsavedDrafts.get(key) === value) unsavedDrafts.delete(key);
    return true;
  } catch {
    if (value !== undefined && unsavedDrafts.get(key) === value && productEditor?.draftKey === key && !workspace.hidden) {
      notice("草稿暂存在当前页面，无法保存到浏览器", true);
    }
    return false;
  }
}

function closeProductEditor() {
  if (!productEditor) return;
  cancelSKUDrag();
  flushProductDraft();
  productEditor = undefined;
  productForm.hidden = true;
  productForm.inert = false;
  byId("product-conflict").hidden = true;
  clearImages();
}

byId("load-latest-product").addEventListener("click", async () => {
  const editor = productEditor;
  if (!editor || productMutation || editor.switching) return;
  const showingBackup = editor.draftKey === editor.backupKey;
  if (!showingBackup && editor.backup && !window.confirm("用当前冲突草稿替换之前保留的草稿？")) return;
  const status = byId("product-editor-status");
  editor.switching = true;
  productForm.inert = true;
  try {
    flushProductDraft();
    const item = await request(`/products/${editor.id}`);
    if (editor !== productEditor) return;
    if (!showingBackup) {
      const backup = readProductDraft();
      if (!await writeProductDraft(editor.backupKey, backup)) throw new Error("无法保留旧草稿，当前表单仍可查看");
      if (editor !== productEditor) return;
      editor.backup = backup;
      if (!await writeProductDraft(editor.key)) throw new Error("无法切换草稿，请重试");
    } else {
      editor.backup = await loadDraft(editor.backupKey);
    }
    if (editor !== productEditor) return;
    editor.item = item;
    editor.draftKey = editor.key;
    const draft = await loadDraft(editor.key);
    if (editor === productEditor) showProductVersion(editor, draft);
  } catch (error) {
    if (editor !== productEditor) return;
    if (error.status === 404) {
      editor.deleted = true;
      renderProductConflict(editor);
    }
    status.classList.add("error");
    message(status, error.message);
  } finally {
    editor.switching = false;
    if (editor === productEditor) productForm.inert = false;
  }
});

byId("view-conflict-draft").addEventListener("click", async () => {
  const editor = productEditor;
  if (!editor || productMutation || editor.switching) return;
  editor.switching = true;
  productForm.inert = true;
  try {
    flushProductDraft();
    const backup = await loadDraft(editor.backupKey);
    if (!backup || editor !== productEditor) return;
    editor.backup = backup;
    editor.draftKey = editor.backupKey;
    showProductVersion(editor, backup);
  } finally {
    editor.switching = false;
    if (editor === productEditor) productForm.inert = false;
  }
});

async function openDialog(dialog, prepare, item) {
  const sequence = ++dialogOpenRequest;
  const key = `${dialog.id}:${item?.id ?? item?.currency ?? "new"}`;
  const draft = unsavedDrafts.has(key) ? unsavedDrafts.get(key) : await draftRequest("get", key).catch(() => undefined);
  if (sequence !== dialogOpenRequest || workspace.hidden || dialogs.some((entry) => entry.open)) return;

  const focus = prepare(item, draft);
  restoreDraftFields(dialog, "[name]", draft?.fields);
  if (dialog === rateDialog) syncRateFields();
  dialogDrafts.set(dialog, { key, dirty: false });
  dialog.showModal();
  dialog.querySelector(".dialog-body").scrollTop = 0;
  focus?.focus();
}

function markDraftDirty(dialog) {
  const draft = dialogDrafts.get(dialog);
  if (draft) draft.dirty = true;
}

function closeDialog(dialog, { discardDraft = false } = {}) {
  const draft = dialogDrafts.get(dialog);
  if (draft?.closing) return draft.closing;
  if (!dialog.open) return;

  const close = () => {
    dialogDrafts.delete(dialog);
    dialog.inert = false;
    dialog.close();
  };
  if (!draft || (!discardDraft && !draft.dirty)) {
    close();
    return;
  }

  const value = discardDraft ? undefined : { fields: readDraftFields(dialog, "[name]") };
  dialog.inert = true;
  draft.closing = draftRequest(discardDraft ? "delete" : "put", draft.key, value)
    .then(() => unsavedDrafts.delete(draft.key))
    .catch(() => {
      unsavedDrafts.set(draft.key, value);
      notice(discardDraft ? "无法清除此浏览器中的表单草稿" : "草稿暂存在当前页面，无法保存到浏览器", true);
    })
    .finally(close);
  return draft.closing;
}

async function submitForm(form, errorElement, handler) {
  if (form.dataset.busy) return;
  form.dataset.busy = "true";
  const buttons = Array.from(form.querySelectorAll("button:not(:disabled)"));
  buttons.forEach((element) => { element.disabled = true; });
  message(errorElement);
  try {
    await handler();
  } catch (error) {
    message(errorElement, error.message);
  } finally {
    delete form.dataset.busy;
    buttons.forEach((element) => { element.disabled = false; });
  }
}

function upsert(list, value, compare) {
  return [...list.filter((item) => item.id !== value.id), value].sort(compare);
}

function productSort(left, right) {
  return right.updatedAt - left.updatedAt || right.id - left.id;
}

function updateProductSummary(item) {
  const { id, name, categoryId, category, updatedAt } = item;
  const summary = { id, name, categoryId, category, updatedAt, coverId: item.images[0] ?? 0,
    skus: item.skus.map(({ code, name, cost, overrides }) => ({
      code, name, cost, unitsPerCarton: overrides?.unitsPerCarton ?? item.logistics.unitsPerCarton,
    })) };
  state.products = upsert(state.products, summary, productSort);
  state.productPage = 0;
}

function categorySort(left, right) {
  return left.name.localeCompare(right.name, "zh-CN") || left.id - right.id;
}

function marketSort(left, right) {
  return left.name.localeCompare(right.name) || left.platform.localeCompare(right.platform) || left.id - right.id;
}

let commandOpener;
let activeCommand;
const visibleCommands = [];

function selectCommand(option) {
  if (activeCommand === option) return;
  activeCommand?.setAttribute("aria-selected", "false");
  activeCommand = option;
  if (!option) {
    commandSearch.removeAttribute("aria-activedescendant");
    return;
  }
  option.setAttribute("aria-selected", "true");
  commandSearch.setAttribute("aria-activedescendant", option.id);
}

function filterCommands() {
  const terms = normalizeCommandText(commandSearch.value).match(/\S+/g);
  visibleCommands.length = 0;
  if (!terms) {
    for (const option of recentCommands) {
      if (option.dataset.hash === state.canonicalHash) continue;
      visibleCommands.push(option);
      if (visibleCommands.length === maxRecentCommands) break;
    }
  }
  const recentCount = visibleCommands.length;
  recentCommandList.replaceChildren(...visibleCommands);
  recentCommandList.parentElement.hidden = recentCount === 0;
  for (const { list, options } of commandGroups) {
    let matches = options;
    if (terms) matches = options.filter(({ dataset }) => terms.every((term) => dataset.search.includes(term)));
    else if (recentCount) matches = options.filter((option) => option.parentElement !== recentCommandList);
    list.replaceChildren(...matches);
    list.parentElement.hidden = !matches.length;
    visibleCommands.push(...matches);
  }
  const count = visibleCommands.length;
  byId("command-count").textContent = `${count} 项操作`;
  commandClear.hidden = !commandSearch.value;
  byId("command-empty").hidden = count !== 0;
  commandList.hidden = count === 0;
  commandSearch.setAttribute("aria-expanded", String(count !== 0));
  commandList.scrollTop = 0;
  selectCommand(visibleCommands[0]);
}

function canOpenCommandPalette() {
  return !workspace.hidden && !skuDrag && !document.querySelector("dialog[open]");
}

function openCommandPalette(opener = document.activeElement) {
  if (!canOpenCommandPalette()) return false;
  commandOpener = opener;
  setNavExpanded(false);
  commandSearch.value = "";
  commandPalette.showModal();
  dialogOpenRequest++;
  filterCommands();
  return true;
}

function closeCommandPalette(restoreFocus = false) {
  if (!commandPalette.open) return;
  commandPalette.close();
  commandSearch.setAttribute("aria-expanded", "false");
  if (restoreFocus) {
    const target = commandOpener.getClientRects().length ? commandOpener : navToggle;
    target.focus({ preventScroll: true });
  }
  commandOpener = null;
}

function executeCommand(option) {
  const hash = option.dataset.hash;
  const sameRoute = state.canonicalHash === hash;
  const previous = recentCommands.indexOf(option);
  if (previous !== 0) {
    if (previous !== -1) recentCommands.splice(previous, 1);
    recentCommands.unshift(option);
    // Keep one spare because the current destination is not suggested.
    if (recentCommands.length > maxRecentCommands + 1) recentCommands.pop();
  }
  closeCommandPalette(sameRoute);
  if (!sameRoute) location.hash = hash;
}

function isComposingKey(event) {
  return event.isComposing || event.keyCode === 229;
}

for (const trigger of document.querySelectorAll('button[aria-controls="command-palette"]')) {
  trigger.addEventListener("click", () => openCommandPalette(trigger));
}
document.addEventListener("keydown", (event) => {
  if (event.defaultPrevented || isComposingKey(event) || event.key.toLowerCase() !== "k" ||
      event.metaKey === event.ctrlKey || event.altKey || event.shiftKey) return;
  if (event.repeat) {
    if (commandPalette.open || canOpenCommandPalette()) event.preventDefault();
    return;
  }
  if (commandPalette.open) closeCommandPalette(true);
  else if (!openCommandPalette()) return;
  event.preventDefault();
});

byId("close-command-palette").addEventListener("click", () => closeCommandPalette(true));
commandPalette.addEventListener("cancel", (event) => {
  event.preventDefault();
  closeCommandPalette(true);
});
commandSearch.addEventListener("input", filterCommands);
commandClear.addEventListener("click", () => {
  commandSearch.value = "";
  filterCommands();
  commandSearch.focus({ preventScroll: true });
});
commandSearch.addEventListener("keydown", (event) => {
  if (!activeCommand || event.defaultPrevented || isComposingKey(event) ||
      event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
  if (event.key === "ArrowUp" || event.key === "ArrowDown") {
    const next = visibleCommands[visibleCommands.indexOf(activeCommand) + (event.key === "ArrowDown" ? 1 : -1)];
    if (next) {
      selectCommand(next);
      next.scrollIntoView({ block: "nearest" });
    }
  } else if (event.key === "Enter") executeCommand(activeCommand);
  else return;
  event.preventDefault();
});
commandList.addEventListener("pointermove", (event) => {
  if (event.pointerType !== "mouse" || event.buttons) return;
  const option = event.target.closest('[role="option"]');
  if (option) selectCommand(option);
});
commandList.addEventListener("click", (event) => {
  const option = event.target.closest('[role="option"]');
  if (option) executeCommand(option);
});

navToggle.addEventListener("click", () => setNavExpanded(navToggle.getAttribute("aria-expanded") !== "true"));
const sidebar = navMenu.closest(".sidebar");
document.addEventListener("keydown", (event) => {
  if (event.key !== "Escape" || navToggle.getAttribute("aria-expanded") !== "true") return;
  event.preventDefault();
  navToggle.focus();
  setNavExpanded(false);
});
sidebar.addEventListener("focusout", (event) => {
  if (event.relatedTarget && !sidebar.contains(event.relatedTarget)) setNavExpanded(false);
});
window.matchMedia("(max-width: 760px)").addEventListener("change", () => setNavExpanded(false));

document.addEventListener("click", (event) => {
  if (navToggle.getAttribute("aria-expanded") === "true" && !navToggle.contains(event.target)) {
    if (navMenu.contains(document.activeElement)) navToggle.focus({ preventScroll: true });
    setNavExpanded(false);
  }
  const target = event.target.closest("button");
  if (!target) return;
  if (target.dataset.close) closeDialog(byId(target.dataset.close));
  if (target.dataset.section) {
    const section = byId(target.dataset.section);
    section.focus({ preventScroll: true });
    section.scrollIntoView({ block: "start" });
  }
  const id = Number(target.dataset.id);
  switch (target.dataset.action) {
    case "copy-product": copyProduct(id, target); break;
    case "new-category": openDialog(categoryDialog, prepareCategory); break;
    case "edit-category": openDialog(categoryDialog, prepareCategory, state.categories.find((item) => item.id === id)); break;
    case "new-shipping-mark": openDialog(shippingMarkDialog, prepareShippingMark); break;
    case "edit-shipping-mark": openDialog(shippingMarkDialog, prepareShippingMark, shippingMarkState.items.get(id)); break;
    case "new-market": openDialog(marketDialog, prepareMarket); break;
    case "edit-market": openDialog(marketDialog, prepareMarket, state.markets.find((item) => item.id === id)); break;
    case "new-rate": openDialog(rateDialog, prepareRate); break;
    case "edit-rate": openDialog(rateDialog, prepareRate, state.rates.find((rate) => rate.currency === target.dataset.id)); break;
    case "quote-product":
      state.selectedProduct = id;
      state.selectedSKU = target.dataset.sku ?? "";
      location.hash = "pricing";
      break;
  }
});

for (const dialog of dialogs) {
  dialog.addEventListener("input", () => markDraftDirty(dialog));
  dialog.addEventListener("cancel", (event) => {
    event.preventDefault();
    if (!dialog.querySelector("form").dataset.busy) closeDialog(dialog);
  });
}

byId("add-sku").addEventListener("click", () => {
  cancelSKUDrag();
  const block = addSKU();
  if (!block) return;
  markProductDraftDirty();
  block.querySelector('[data-sku="code"]').focus();
});
skuTable.addEventListener("click", (event) => {
  const block = event.target.closest(".sku-block");
  if (!block) return;
  const toggle = event.target.closest("[data-toggle-sku-overrides]");
  if (toggle) {
    setSKUOverridesOpen(block, toggle.getAttribute("aria-expanded") === "false");
    return;
  }
  if (!event.target.closest("[data-remove-sku]") || skuTable.tBodies.length <= 1) return;
  cancelSKUDrag();
  setProductImage(block.querySelector("[data-image-upload]"));
  block.remove();
  updateSKULabels();
  markProductDraftDirty();
  byId("add-sku").focus();
});
skuTable.addEventListener("pointerdown", (event) => {
  const handle = event.target.closest(".sku-sort-handle");
  if (!handle || skuDrag || !event.isPrimary || event.button !== 0) return;
  skuDrag = { block: handle.closest(".sku-block"), handle, pointerId: event.pointerId, startY: event.clientY, frame: 0 };
  skuTable.setPointerCapture(event.pointerId);
});
skuTable.addEventListener("pointermove", (event) => {
  if (event.pointerId !== skuDrag?.pointerId) return;
  skuDrag.x = event.clientX;
  skuDrag.y = event.clientY;
  if (skuDrag.frame || Math.abs(skuDrag.y - skuDrag.startY) < 5) return;
  skuDrag.block.classList.add("sku-dragging");
  updateSKUDrag();
});
skuTable.addEventListener("pointerup", (event) => {
  if (event.pointerId !== skuDrag?.pointerId) return;
  const { block, handle, frame } = skuDrag;
  const anchor = frame ? skuDropAnchor(block, event.clientX, event.clientY) : undefined;
  cancelSKUDrag();
  if (anchor === undefined) return;
  moveSKU(block, anchor);
  handle.focus({ preventScroll: true });
});
for (const type of ["pointercancel", "lostpointercapture"]) {
  skuTable.addEventListener(type, (event) => {
    if (event.pointerId === skuDrag?.pointerId) cancelSKUDrag();
  });
}
document.addEventListener("keydown", (event) => {
  if (event.key === "Escape" && skuDrag) {
    event.preventDefault();
    cancelSKUDrag();
  }
});
skuTable.addEventListener("keydown", (event) => {
  const handle = event.target.closest(".sku-sort-handle");
  if (!handle || event.altKey || event.ctrlKey || event.metaKey || !["ArrowUp", "ArrowDown"].includes(event.key)) return;
  event.preventDefault();
  const block = handle.closest(".sku-block");
  const up = event.key === "ArrowUp";
  const neighbor = up ? block.previousElementSibling : block.nextElementSibling;
  if (!neighbor?.classList.contains("sku-block")) return;
  cancelSKUDrag();
  moveSKU(block, up ? neighbor : neighbor.nextElementSibling);
  handle.focus();
});

productForm.addEventListener("input", markProductDraftDirty);
window.addEventListener("pagehide", flushProductDraft);
document.addEventListener("visibilitychange", () => {
  if (document.hidden) flushProductDraft();
});

productForm.addEventListener("invalid", (event) => {
  const overrides = event.target.closest(".sku-overrides");
  if (overrides) setSKUOverridesOpen(overrides.closest(".sku-block"), true);
}, true);

function imageError(file) {
  if (file.size > 5 * 1024 * 1024) return "单张图片最多 5 MB";
  const accepted = file.type ? ["image/jpeg", "image/png", "image/gif", "image/webp"].includes(file.type) : /\.(jpe?g|png|gif|webp)$/i.test(file.name);
  if (!file.size || !accepted) return "请上传 JPG、PNG、GIF 或 WebP 图片";
  return "";
}

for (const type of ["dragover", "drop"]) {
  document.addEventListener(type, (event) => {
    if (event.defaultPrevented || !productEditor || productForm.hidden || !isFileDrag(event)) return;
    event.preventDefault();
    if (event.type === "dragover") event.dataTransfer.dropEffect = "none";
  });
}

function copyProduct(id, control) {
  if (productMutation) return;
  control.disabled = true;
  notice("正在复制商品…");
  productMutation = request(`/products/${id}/copy`, { method: "POST" }).then((item) => {
    if (workspace.hidden) return;
    state.productRequest++;
    updateProductSummary(item);
    if (state.view === "products") {
      history.pushState(null, "", `#products/${item.id}/edit`);
      navigate(true);
      notice("商品已复制");
    } else render();
  }).catch((error) => {
    if (!workspace.hidden && state.view === "products") notice(error.message, true);
  }).finally(() => {
    control.disabled = false;
    productMutation = undefined;
  });
}

function mutateProduct(mutation, success, selectForPricing = false) {
  const editor = productEditor;
  if (!editor || productMutation || editor.switching) return;
  cancelSKUDrag();
  if (editor.conflict || editor.deleted || editor.draftKey === editor.backupKey) {
    message(byId("product-error"), "请在最新版本上保存或删除商品");
    return;
  }
  const sections = productForm.querySelector(".product-form-sections");
  productMutation = submitForm(productForm, byId("product-error"), async () => {
    const pending = mutation(editor.id);
    sections.inert = true;
    let item;
    try {
      item = await pending;
    } catch (error) {
      if (editor === productEditor && (error.status === 409 || (editor.id && error.status === 404))) {
        editor.conflict = true;
        editor.deleted = error.status === 404;
        writeProductDraft(editor.draftKey, readProductDraft());
        renderProductConflict(editor);
        window.scrollTo(0, 0);
        byId("product-conflict").querySelector("button:not([hidden])")?.focus({ preventScroll: true });
      }
      throw error;
    }
    state.productRequest++;
    if (item) updateProductSummary(item);
    else {
      state.products = state.products.filter((product) => product.id !== editor.id);
      archiveSelection.delete(editor.id);
    }
    if (editor === productEditor) {
      clearTimeout(editor.timer);
      editor.timer = null;
    }
    const draftCleared = await writeProductDraft(editor.draftKey);
    if (!item && editor.backup) await writeProductDraft(editor.backupKey);
    if (workspace.hidden) return;
    if (editor === productEditor && location.hash === `#${editor.hash}`) {
      if (selectForPricing && editor.returnHref === "#pricing") {
        state.selectedProduct = item.id;
        state.selectedSKU = "";
      }
      history.replaceState(null, "", editor.returnHref);
      navigate(true);
      notice(draftCleared ? success : `${success}，但无法清除此浏览器中的表单草稿`, !draftCleared);
    } else {
      render();
    }
  }).finally(() => {
    sections.inert = false;
    productMutation = undefined;
  });
}

productForm.addEventListener("submit", (event) => {
  event.preventDefault();
  mutateProduct((id) => request(id ? `/products/${id}` : "/products", {
    method: id ? "PUT" : "POST", body: productPayload(),
  }), "商品已保存", true);
});

categoryForm.addEventListener("submit", (event) => {
  event.preventDefault();
  submitForm(categoryForm, byId("category-error"), async () => {
    const id = state.categoryId;
    const item = await request(id ? `/categories/${id}` : "/categories", {
      method: id ? "PUT" : "POST", body: { name: categoryForm.elements.name.value },
    });
    state.categories = upsert(state.categories, item, categorySort);
    await closeDialog(categoryDialog, { discardDraft: true });
    render();
    notice("分类已保存");
  });
});

function syncRateFields() {
  rateForm.elements.manualRate.required = !rateForm.elements.autoSync.checked;
}

rateForm.elements.autoSync.addEventListener("change", syncRateFields);

rateForm.addEventListener("submit", (event) => {
  event.preventDefault();
  submitForm(rateForm, byId("rate-error"), async () => {
    const { currency, manualRate, autoSync } = rateForm.elements;
    const code = currency.value.trim().toUpperCase();
    if (!currency.readOnly && state.rates.some((rate) => rate.currency === code)) {
      throw new Error("该币种已存在，请在汇率列表中编辑");
    }
    ++state.rateRequest;
    const rate = await request(`/exchange-rates/${encodeURIComponent(code)}`, {
      method: "PUT", body: { manualRate: manualRate.value ? manualRate.valueAsNumber : null, autoSync: autoSync.checked },
    });
    state.rates = [...state.rates.filter((item) => item.currency !== rate.currency), rate]
      .sort((left, right) => left.currency.localeCompare(right.currency));
    await closeDialog(rateDialog, { discardDraft: true });
    render();
    notice("汇率已保存");
  });
});

syncRates.addEventListener("click", async () => {
  if (state.syncingRates || rateForm.dataset.busy) return;
  const sequence = ++state.rateRequest;
  state.syncingRates = true;
  syncRates.disabled = true;
  syncRates.textContent = "正在同步…";
  notice();
  try {
    const rates = await request("/exchange-rates/sync", { method: "POST" });
    if (sequence !== state.rateRequest || workspace.hidden) return;
    state.rates = rates;
    const updated = rates.some((rate) => rate.autoSync && rate.attemptedAt > rate.syncedAt);
    if (state.view === "rates") notice(updated ? "同步结束，部分币种未更新。" : "汇率已同步");
  } catch (error) {
    if (sequence === state.rateRequest && !workspace.hidden && state.view === "rates") notice(error.message, true);
  } finally {
    state.syncingRates = false;
    syncRates.textContent = "立即同步";
    if (!workspace.hidden && state.view === "rates") {
      renderRates();
      await refreshRates();
    }
  }
});

marketForm.addEventListener("submit", (event) => {
  event.preventDefault();
  submitForm(marketForm, byId("market-error"), async () => {
    const id = state.marketId;
    const profile = await request(id ? `/markets/${id}` : "/markets", {
      method: id ? "PUT" : "POST", body: marketPayload(),
    });
    state.markets = upsert(state.markets, profile, marketSort);
    await closeDialog(marketDialog, { discardDraft: true });
    render();
    notice("市场配置已保存");
  });
});

function mutateShippingMark(method, body) {
  const item = shippingMarkState.editing;
  submitForm(shippingMarkForm, byId("shipping-mark-error"), async () => {
    const saved = await request(item ? `${shippingMarksPath}/${item.id}` : shippingMarksPath, { method, body });
    if (workspace.hidden) return;
    shippingMarkState.sequence++;
    if (method === "DELETE") shippingMarkState.items.delete(item.id);
    else shippingMarkState.items.set(saved.id, saved);
    await closeDialog(shippingMarkDialog, { discardDraft: true });
    if (!workspace.hidden && state.view === "shipping-mark") {
      renderShippingMarks();
      notice(method === "DELETE" ? "唛头已删除" : "唛头已保存");
    }
  });
}

shippingMarkForm.addEventListener("submit", (event) => {
  event.preventDefault();
  const { name, text } = shippingMarkForm.elements;
  mutateShippingMark(shippingMarkState.editing ? "PUT" : "POST", { name: name.value, text: text.value });
});
byId("delete-shipping-mark").addEventListener("click", () => {
  const item = shippingMarkState.editing;
  if (item && window.confirm(`删除「${item.name}」？此操作无法撤销。`)) mutateShippingMark("DELETE");
});
byId("shipping-mark-retry").addEventListener("click", loadShippingMarks);

byId("delete-product").addEventListener("click", () => {
  const item = productEditor?.item;
  if (!item || !window.confirm(`删除「${item.name}」及其 SKU 和图片？此操作无法撤销。`)) return;
  mutateProduct((id) => request(`/products/${id}?revision=${productEditor.revision}`, { method: "DELETE" }), "商品已删除");
});

byId("delete-category").addEventListener("click", () => {
  const item = state.categories.find((entry) => entry.id === state.categoryId);
  if (!item || !window.confirm(`删除分类「${item.name}」？`)) return;
  submitForm(categoryForm, byId("category-error"), async () => {
    await request(`/categories/${item.id}`, { method: "DELETE" });
    state.categories = state.categories.filter((entry) => entry.id !== item.id);
    await closeDialog(categoryDialog, { discardDraft: true });
    render();
    notice("分类已删除");
  });
});

byId("delete-market").addEventListener("click", () => {
  const profile = state.markets.find((market) => market.id === state.marketId);
  if (!profile || !window.confirm(`删除「${profile.name} / ${profile.platform}」的定价配置？`)) return;
  submitForm(marketForm, byId("market-error"), async () => {
    await request(`/markets/${profile.id}`, { method: "DELETE" });
    state.markets = state.markets.filter((market) => market.id !== profile.id);
    await closeDialog(marketDialog, { discardDraft: true });
    render();
    notice("市场配置已删除");
  });
});

const mcpURL = new URL("/mcp", location.origin).href;
byId("mcp-url").value = mcpURL;
byId("mcp-example-code").value = JSON.stringify({
  $schema: "https://opencode.ai/config.json",
  mcp: { servers: { farshore: {
    type: "remote", url: mcpURL, oauth: false,
    headers: { Authorization: "Bearer {env:FARSHORE_MCP_TOKEN}" },
  } } },
}, null, 2);
byId("mcp-generate").addEventListener("click", () => {
  if (mcpState.source === "managed" && !window.confirm("重新生成后，旧 token 将立即失效。继续吗？")) return;
  updateMCP("POST");
});
byId("mcp-revoke").addEventListener("click", () => {
  if (window.confirm("撤销 token 并关闭 MCP？使用该 token 的客户端将无法继续连接。")) updateMCP("DELETE");
});
byId("mcp-retry").addEventListener("click", () => updateMCP());
byId("mcp-toggle-token").addEventListener("click", () => {
  const field = byId("mcp-token");
  field.type = field.type === "password" ? "text" : "password";
  renderMCP();
});
for (const control of document.querySelectorAll("[data-mcp-copy]")) {
  control.addEventListener("click", () => copyMCPField(byId(control.dataset.mcpCopy)));
}

byId("login-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const form = event.currentTarget;
  const submit = form.querySelector("button");
  if (submit.disabled) return;
  submit.disabled = true;
  message(byId("login-error"));
  try {
    await request("/session", { method: "POST", body: { code: form.elements.code.value } });
    form.reset();
    await start();
  } catch (error) {
    message(byId("login-error"), error.message);
  } finally {
    submit.disabled = false;
  }
});

byId("logout").addEventListener("click", async () => {
  try {
    await request("/session", { method: "DELETE" });
    await showLogin();
  } catch (error) {
    notice(error.message, true);
  }
});

quoteProduct.addEventListener("change", () => {
  state.selectedProduct = Number(quoteProduct.value);
  state.selectedSKU = "";
  renderPricing();
});
quoteSKU.addEventListener("change", () => {
  state.selectedSKU = quoteSKU.value;
  loadQuotes(state.selectedProduct, state.selectedSKU);
});
byId("add-profit-line").addEventListener("click", () => {
  const line = addProfitLine();
  clearOrderProfitResult();
  line.querySelector('[name="productId"]').focus();
});
profitLines.addEventListener("click", (event) => {
  const remove = event.target.closest("[data-remove-profit-line]");
  if (!remove || profitLines.children.length <= 1) return;
  const line = remove.closest(".profit-line");
  const next = line.nextElementSibling || line.previousElementSibling;
  line.remove();
  updateProfitLineControls();
  clearOrderProfitResult();
  next.querySelector('[name="productId"]').focus();
});
profitLines.addEventListener("change", (event) => {
  if (event.target.name !== "productId") return;
  const line = event.target.closest(".profit-line");
  line.querySelector('[name="skuCode"]').value = "";
  renderLineSKUs(line, true);
});
profitForm.addEventListener("input", clearOrderProfitResult);
byId("reset-profit").addEventListener("click", () => {
  resetOrderProfit();
  renderOrderProfit();
  profitForm.elements.received.focus();
});
profitForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  if (calculateProfit.disabled) return;
  clearOrderProfitResult();
  const sequence = profitRequest;
  const status = byId("profit-status");
  const { currency, received, marketId, extraCostCny } = profitForm.elements;
  const settlementCurrency = currency.value;
  calculateProfit.disabled = true;
  status.classList.remove("error");
  message(status, "正在计算订单利润…");
  try {
    const result = await request("/order-profit", {
      method: "POST",
      body: {
        currency: settlementCurrency,
        received: received.valueAsNumber,
        marketId: Number(marketId.value),
        extraCostCny: extraCostCny.value === "" ? 0 : extraCostCny.valueAsNumber,
        items: Array.from(profitLines.children, (line) => ({
          productId: Number(line.querySelector('[name="productId"]').value),
          skuCode: line.querySelector('[name="skuCode"]').value,
          quantity: line.querySelector('[name="quantity"]').valueAsNumber,
        })),
      },
    });
    if (sequence !== profitRequest) return;
    showOrderProfit(result, settlementCurrency);
    message(status);
  } catch (error) {
    if (sequence !== profitRequest) return;
    status.classList.add("error");
    message(status, error.message);
  } finally {
    if (sequence === profitRequest) calculateProfit.disabled = false;
  }
});
purchaseFilters.addEventListener("submit", (event) => {
  event.preventDefault();
  searchPurchases();
});
byId("clear-purchase-filters").addEventListener("click", () => {
  purchaseFilters.reset();
  searchPurchases();
  purchaseFilters.elements.q.focus();
});
byId("previous-purchases").addEventListener("click", () => {
  purchaseState.offset -= purchasesPerPage;
  loadPurchaseOrders();
});
byId("next-purchases").addEventListener("click", () => {
  purchaseState.offset += purchasesPerPage;
  loadPurchaseOrders();
});
byId("add-purchase-line").addEventListener("click", () => {
  byId("purchase-sku-search").value = "";
  renderPurchaseSkuOptions();
  purchaseSkuDialog.showModal();
});
purchaseSkuDialog.addEventListener("close", () => purchaseSkuOptions.replaceChildren());
byId("purchase-sku-search").addEventListener("input", filterPurchaseSkuOptions);
purchaseSkuOptions.addEventListener("change", updatePurchaseSkuSelection);
byId("purchase-sku-all").addEventListener("change", (event) => {
  for (const input of visiblePurchaseSkuOptions()) input.checked = event.target.checked;
  updatePurchaseSkuSelection();
});
byId("confirm-purchase-skus").addEventListener("click", () => {
  if (!purchaseSkuDialog.open) return;
  const selected = pendingPurchaseSkuOptions();
  if (!selected.length || selected.length + purchaseLineRows().length > maxPurchaseLines) return;
  const fragment = document.createDocumentFragment();
  for (const input of selected) {
    fragment.append(createPurchaseLine({ productId: input.closest("fieldset").dataset.productId, skuCode: input.value }));
  }
  const quantity = fragment.firstElementChild.querySelector('[name="quantity"]');
  purchaseLines.append(fragment);
  purchaseEdited();
  updatePurchaseLineControls();
  purchaseSkuDialog.close();
  quantity.focus();
});
purchaseLines.addEventListener("click", (event) => {
  const remove = event.target.closest("[data-remove-purchase]");
  if (!remove) return;
  const line = remove.closest(".purchase-line");
  const rows = purchaseLineRows();
  const index = rows.indexOf(line);
  const next = rows[index + 1] || rows[index - 1];
  line.remove();
  purchaseEdited();
  updatePurchaseLineControls();
  const focus = next?.querySelector('[name="productId"], [name="quantity"]') || byId("add-purchase-line");
  focus.focus();
});
purchaseLines.addEventListener("change", (event) => {
  const name = event.target.name;
  if (name !== "productId" && name !== "skuCode") return;
  const line = event.target.closest(".purchase-line");
  if (name === "productId") {
    line.querySelector('[name="skuCode"]').value = "";
    renderLineSKUs(line, true);
  }
  prefillPurchasePrice(line);
  if (name === "productId") updatePurchaseLineControls();
  else {
    updatePurchaseSkuChoices(purchaseLineRows());
    updatePurchaseTotal();
  }
});
function purchaseEdited() {
  const link = byId("export-purchase-labels");
  if (link.hidden) return;
  link.hidden = true;
  purchaseStatus(byId("purchase-load-status"), "采购单有未保存的更改，保存后可导出最新标签。");
}

purchaseForm.addEventListener("input", (event) => {
  purchaseEdited();
  if (event.target.name === "unitPrice" || event.target.name === "quantity") updatePurchaseTotal();
});
purchaseForm.addEventListener("submit", savePurchase);
byId("product-rows").addEventListener("change", (event) => {
  if (event.target.name !== "archive-product") return;
  recordArchiveChoice(event.target);
  updateArchiveControls();
});
byId("select-product-page").addEventListener("change", (event) => {
  for (const choice of archiveChoices()) {
    choice.checked = event.target.checked;
    recordArchiveChoice(choice);
  }
  updateArchiveControls();
});
byId("clear-product-selection").addEventListener("click", () => {
  archiveSelection.clear();
  for (const choice of archiveChoices()) choice.checked = false;
  updateArchiveControls();
  (byId("select-product-page").disabled ? byId("product-search") : byId("select-product-page")).focus();
});
byId("export-products").addEventListener("click", () => transferProducts());
byId("import-products").addEventListener("click", () => byId("product-archive-file").click());
byId("product-archive-file").addEventListener("change", (event) => {
  const [file] = event.target.files;
  if (!file) return;
  byId("product-import-filename").textContent = file.name;
  productImportDialog.showModal();
});
productImportForm.addEventListener("submit", (event) => {
  event.preventDefault();
  const archive = new FormData(productImportForm);
  productImportDialog.close();
  transferProducts(archive);
});
productImportDialog.addEventListener("close", () => {
  productImportForm.reset();
  byId("product-import-filename").textContent = "";
});
byId("product-search").addEventListener("input", () => {
  state.productPage = 0;
  renderProducts();
});
byId("previous-products").addEventListener("click", () => {
  state.productPage--;
  renderProducts();
});
byId("next-products").addEventListener("click", () => {
  state.productPage++;
  renderProducts();
});
byId("clear-product-search").addEventListener("click", () => {
  const search = byId("product-search");
  search.value = "";
  search.focus();
  state.productPage = 0;
  renderProducts();
});
window.addEventListener("hashchange", () => {
  if (!workspace.hidden) navigate(true);
});
window.setInterval(() => {
  if (workspace.hidden || document.hidden) return;
  if (state.view === "markets") refreshPendingFixedFees();
  if (state.view === "rates") refreshRates();
  if (state.view === "pricing" && state.selectedProduct && state.selectedSKU) {
    loadQuotes(state.selectedProduct, state.selectedSKU, true);
  }
}, 60 * 1000);
mountImageUpload(coverUpload);
start().catch((error) => {
  byId("startup").textContent = `无法加载工作台。${error.message}，请刷新页面重试。`;
});
