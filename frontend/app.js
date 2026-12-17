import { createElement, createRef } from "react";
import { flushSync } from "react-dom";
import { createRoot } from "react-dom/client";
import { Toaster, toast } from "sonner";
import { Catalog, quoteChoices, skuOptionText } from "./catalog.jsx";
import { CategoryList } from "./category-list.jsx";
import { bindCatalogValidation, catalogPicker, closeCatalogPicker, mountCatalogPicker } from "./catalog-picker.jsx";
import { badgeProps } from "./components/ui/badge.jsx";
import { Checkbox } from "./components/ui/checkbox.jsx";
import { Field, FieldLabel } from "./components/ui/field.jsx";
import { mountDialogForms } from "./dialog-forms.jsx";
import { LogisticsFields } from "./editor-fields.jsx";
import { Pagination } from "./components/ui/pagination.jsx";
import { moneyFormats, numbers, purchaseMoney, purchaseNumber, quoteRateSources } from "./lib/format.js";
import { ProfitLineContents, PurchaseLineContents } from "./order-lines.jsx";
import { ProductImageUpload } from "./product-image-upload.jsx";
import { localPurchaseDate } from "./purchase-date-picker.jsx";
import { PurchaseSkuPicker } from "./purchase-sku-picker.jsx";
import { PurchaseTable } from "./purchase-table.jsx";
import { QuoteTable } from "./quote-table.jsx";
import { MarketTable, RateTable, ShippingMarkTable } from "./settings-tables.jsx";
import { WorkspaceTabs } from "./workspace-tabs.jsx";
import { cancelConfirmation, confirmAction, ImportConflictOptions } from "./workspace-controls.jsx";
import { mountWorkspaceNavigation, navigationItems } from "./workspace-navigation.jsx";
import { mountWorkspaceViews, SKULabelPages } from "./workspace-views.jsx";
import { createCommandPalette } from "./command-palette.jsx";
import { closeFormDialog, isFormDialogOpen, openFormDialog } from "./form-dialogs.jsx";
import { createSKUSorting } from "./sku-sorting.js";
import { SKUTable } from "./sku-table.jsx";

const byId = (id) => document.getElementById(id);
const closePurchaseDatePickers = mountWorkspaceViews();
mountDialogForms(byId("form-dialogs"));
const workspace = byId("workspace");
let workspaceId;
createRoot(byId("notifications")).render(createElement(Toaster, {
  position: "bottom-right", theme: "light", richColors: true, containerAriaLabel: "操作通知",
  className: "tw:max-w-[calc(100%-2rem)]",
  toastOptions: { classNames: { success: "tw:pointer-events-none tw:ms-auto tw:max-w-full tw:w-fit!" } },
}));
const navigation = mountWorkspaceNavigation(byId("workspace-navigation"), {
  onNavigate(event, view) {
    if (!isPlainClick(event)) return;
    event.preventDefault();
    openWorkspaceTab(view, true);
  },
  onCommand: openCommandPalette,
  onLogout: logout,
});
const tabLabels = new Map(navigationItems.map((item) => [item.view, item]));
const workspaceTabs = new Map();
const workspaceTabsElement = byId("workspace-tabs");
const tabsRoot = createRoot(workspaceTabsElement);
new ResizeObserver(([entry]) => {
  workspace.style.setProperty("--workspace-tabs-height", `${entry.borderBoxSize[0].blockSize}px`);
}).observe(workspaceTabsElement, { box: "border-box" });
const categoriesRoot = createRoot(byId("category-list"));
const marketTableRoot = createRoot(byId("market-table"));
const rateTableRoot = createRoot(byId("rate-table"));
const shippingMarkTableRoot = createRoot(byId("shipping-mark-table"));
const quoteTableRoot = createRoot(byId("quote-table"));
const purchaseTableRoot = createRoot(byId("purchase-table"));
let activeTab;
const commandPalette = createCommandPalette(navigationItems,
  document.querySelectorAll('#products .page-header a[href="#products/new"], #purchase-orders .page-header a[href="#purchase-orders/new"]'),
  () => Array.from(workspace.querySelectorAll('button[aria-controls="command-palette"]')).find((button) => button.getClientRects().length),
  () => state.canonicalHash);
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
const syncRates = byId("sync-rates");
const skuTableRoot = createRoot(byId("sku-editor-table"));
const productLogistics = byId("spu-logistics");
const productLogisticsRoot = createRoot(productLogistics);
const skuRows = [];
let skuRowId = 0;
flushSync(() => {
  skuTableRoot.render(createElement(SKUTable, { rows: skuRows }));
  productLogisticsRoot.render(createElement(LogisticsFields, { required: true }));
});
const skuTable = byId("sku-table");
const imageUploads = new Map();
const skuSorting = createSKUSorting(skuTable, canEditProduct, moveSKU);
const coverUpload = byId("cover-upload");
const quoteProduct = byId("quote-product");
const quoteSKU = byId("quote-sku");
const productPickerOptions = { label: "商品", searchLabel: "搜索商品名称", placeholder: "选择商品" };
const skuPickerOptions = { label: "SKU", searchLabel: "搜索 SKU 编码或名称", placeholder: "选择 SKU" };
const lineCatalogFields = "[data-catalog-field] > select";
const editorLineRoots = new WeakMap();
mountCatalogPicker(quoteProduct, productPickerOptions);
mountCatalogPicker(quoteSKU, skuPickerOptions);
const setQuoteExport = bindReportExport("quote-export", "quote-export-status", () => {
  toast.error("商品已更新，本次未导出。请核对最新报价后再导出。");
  refreshProducts();
});
const profitForm = byId("order-profit-form");
bindCatalogValidation(profitForm);
const profitLines = byId("profit-lines");
const calculateProfit = byId("calculate-profit");
const maxProfitLines = 100;
let profitRequest = 0;
const maxProductImageBytes = 48 * 1024 * 1024;
const uploadUnits = 1024 * 1024;
const archiveSelection = new Set();
const productExportToast = "product-export";
const productImportDialog = byId("product-import-dialog");
const productImportForm = byId("product-import-form");
const importConflictRoot = createRoot(byId("import-conflict-options"));
let importConflictVersion = 0;
let archiveAction = "";
let productExportError = "";
let catalogRoot;
const views = new Set(["products", "product-editor", "sku-labels", "categories", "pricing", "order-profit", "purchase-orders", "purchase-editor", "markets", "rates", "shipping-mark", "mcp"]);
const skuLabelSelection = byId("sku-label-selection");
const skuLabelOutput = byId("sku-label-output");
const skuLabelRoot = createRoot(skuLabelOutput);
const skuLabelURLs = new Set();
const printSKULabels = byId("print-sku-labels");
const skuLabelsPerPage = 8;
const skuLabelGraphemes = typeof Intl.Segmenter === "function" ? new Intl.Segmenter("zh-CN", { granularity: "grapheme" }) : null;
let skuLabelItems;
let skuLabelRequest = 0;
const purchaseForm = byId("purchase-form");
const setLabelExport = bindReportExport("export-purchase-labels", "purchase-load-status");
const setCustomsExport = bindReportExport("export-purchase-customs", "purchase-load-status");
bindCatalogValidation(purchaseForm);
const purchaseLines = byId("purchase-lines");
const purchaseFilters = byId("purchase-filters");
const purchasePages = byId("purchase-pages");
const purchasePagesRoot = createRoot(purchasePages);
const purchaseListPath = "/purchase-orders";
const purchasesPerPage = 50;
const maxPurchaseLines = 100;
const purchaseSelection = new Set();
const purchaseState = { listRequest: 0, editorRequest: 0, offset: 0, filters: "", order: null, items: [], exportController: null, exportError: "", catalogDirty: false };
const purchaseSkuDialog = byId("purchase-sku-dialog");
const purchaseSkuRoot = createRoot(byId("purchase-sku-picker"));
const rateAutoSyncRoot = createRoot(byId("rate-auto-sync"));
let rateAutoSync = true;
const shippingMarkForm = byId("shipping-mark-form");
const shippingMarksPath = "/shipping-marks";
const shippingMarkState = { items: new Map(), editing: null, sequence: 0, itemsVersion: 0 };
const mcpState = { source: "", token: "", pendingMethod: "", failed: false, sequence: 0 };
const state = {
  products: [], categories: [], markets: [], rates: [], view: "products", canonicalHash: "#products",
  categoryId: 0, marketId: 0, rateRequest: 0, syncingRates: false, productRequest: 0, categoryRequest: 0,
  productImages: new Map(), selectedProduct: 0, quoteQuery: "", quoteRequest: 0,
};
const dates = new Intl.DateTimeFormat("zh-CN", { dateStyle: "medium" });

function node(tag, value, className) {
  const element = document.createElement(tag);
  if (value !== undefined) element.textContent = value;
  if (className) element.className = className;
  return element;
}

function message(element, value = "") {
  element.textContent = value;
  element.hidden = !value;
}

function alertMessage(element, value = "", variant = "default") {
  element.dataset.variant = variant;
  element.querySelector('[data-slot="alert-message"]').textContent = value;
  element.hidden = !value;
}

function notice(value = "", error = false) {
  alertMessage(byId("notice"), value, error ? "destructive" : "success");
}

function notifySuccess(value) {
  if (!workspace.hidden) toast.success(value);
}

function workspaceURL(path) {
  return `/api${path}${path.includes("?") ? "&" : "?"}workspace=${workspaceId}`;
}

function imageURL(id) {
  return workspaceURL(`/images/${id}`);
}

async function request(path, options = {}, responseType = "json") {
  const init = { ...options };
  if (options.body && !(options.body instanceof FormData)) {
    init.headers = { "Content-Type": "application/json" };
    init.body = JSON.stringify(options.body);
  }
  const response = await fetch(path === "/session" ? "/api/session" : workspaceURL(path), init);
  if (response.status === 401 && path !== "/session") await showLogin();
  if (response.status === 204) return null;
  if (response.ok && responseType === "blob") return response.blob();
  const payload = await response.json().catch(() => null);
  if (!response.ok) throw Object.assign(new Error(payload?.error || `请求失败（${response.status}）`), { status: response.status, field: payload?.field });
  return payload;
}

function downloadBlob(blob, filename) {
  const link = node("a");
  const url = URL.createObjectURL(blob);
  link.href = url;
  link.download = filename;
  link.click();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}

function bindReportExport(buttonId, statusId, onConflict) {
  const button = byId(buttonId);
  const status = byId(statusId);
  let report;
  function setBusy(busy) {
    button.disabled = busy;
    setButtonBusy(button, busy);
  }
  button.addEventListener("click", async () => {
    if (!report || button.disabled) return;
    const { path, filename, controller } = report;
    const { signal } = controller;
    setBusy(true);
    alertMessage(status);
    try {
      const blob = await request(path, { signal }, "blob");
      if (!signal.aborted && !workspace.hidden) downloadBlob(blob, filename);
    } catch (error) {
      if (!signal.aborted && !workspace.hidden) {
        const reason = error.status ? error.message : "请检查网络连接后重试";
        alertMessage(status, `导出失败，${reason}`, "destructive");
        if (error.status === 409) onConflict?.();
      }
    } finally {
      if (!signal.aborted) setBusy(false);
    }
  });
  return (path, filename) => {
    if (path === report?.path) return;
    report?.controller.abort();
    report = path ? { path, filename, controller: new AbortController() } : undefined;
    button.hidden = !report;
    setBusy(false);
    alertMessage(status);
  };
}

async function showLogin() {
  setQuoteExport();
  archiveSelection.clear();
  catalogRoot?.unmount();
  catalogRoot = undefined;
  closeFormDialog(productImportDialog);
  closeCatalogPicker();
  closePurchaseDatePickers();
  commandPalette.reset();
  cancelConfirmation();
  navigation.close();
  toast.dismiss();
  dialogOpenRequest++;
  workspace.hidden = true;
  workspaceTabs.clear();
  activeTab = undefined;
  tabsRoot.render(null);
  shippingMarkState.sequence++;
  shippingMarkState.items.clear();
  shippingMarkState.editing = null;
  shippingMarkTableRoot.render(null);
  closeProductEditor();
  clearSKULabels();
  await Promise.all(dialogs.map((dialog) => closeDialog(dialog)));
  state.quoteRequest++;
  state.rateRequest++;
  state.productRequest++;
  state.categoryRequest++;
  Object.assign(mcpState, { source: "", token: "", pendingMethod: "", failed: false, sequence: mcpState.sequence + 1 });
  byId("mcp-token").type = "password";
  renderMCP();
  setProducts([]);
  state.categories = [];
  state.markets = [];
  state.rates = [];
  state.selectedProduct = 0;
  state.quoteQuery = "";
  resetOrderProfit();
  resetPurchases();
  categoriesRoot.render(null);
  marketTableRoot.render(null);
  rateTableRoot.render(null);
  quoteTableRoot.render(null);
  quoteProduct.replaceChildren();
  quoteSKU.replaceChildren();
  productForm.reset();
  productForm.elements.categoryId.replaceChildren(new Option("未分类", 0));
  categoryForm.reset();
  marketForm.reset();
  rateForm.reset();
  shippingMarkForm.reset();
  clearSKURows();
  byId("startup").hidden = true;
  loginView.hidden = false;
  byId("login-form").elements.code.focus();
}

async function start() {
  const session = await request("/session");
  navigation.setLogoutRequired(session.required);
  if (!session.authenticated) {
    await showLogin();
    return;
  }
  if (!session.workspaceId) throw new Error("无法识别当前数据库，请检查服务版本");
  if (workspaceId && workspaceId !== session.workspaceId) {
    // Discard pending callbacks from the previous workspace after signing in again.
    location.reload();
    return;
  }
  workspaceId = session.workspaceId;
  const [products, categories, markets, rates] = await Promise.all([
    request("/products?summary=1"), request("/categories"), request("/markets"), request("/exchange-rates"),
  ]);
  setProducts(products);
  state.categories = categories.sort(categorySort);
  state.markets = markets;
  state.rates = rates;
  byId("startup").hidden = true;
  loginView.hidden = true;
  workspace.hidden = false;
  navigate();
}

function renderWorkspaceTabs() {
  const tabs = Array.from(workspaceTabs, ([view, { panel }]) => ({ view, panel, ...tabLabels.get(view) }));
  tabsRoot.render(createElement(WorkspaceTabs, { tabs, active: activeTab, onOpen: openWorkspaceTab, onClose: closeWorkspaceTab }));
}

function isPlainClick(event) {
  return event.button === 0 && !event.altKey && !event.ctrlKey && !event.metaKey && !event.shiftKey;
}

function returnToProductList() {
  workspaceTabs.set("products", { href: "#products", panel: "products" });
  closeProductEditor();
}

function openWorkspaceTab(view, focusHeading = false) {
  const href = workspaceTabs.get(view)?.href ?? `#${view}`;
  if (activeTab === view && href === location.hash) {
    navigation.close();
    if (focusHeading) byId(`${state.view}-title`).focus({ preventScroll: true });
    return;
  }
  if (href !== location.hash) history.pushState(null, "", href);
  navigate(focusHeading);
  if (!focusHeading) window.scrollTo(0, 0);
}

function closeWorkspaceTab(view) {
  const tabs = Array.from(workspaceTabs.keys());
  const index = tabs.indexOf(view);
  if (index <= 0) return;
  workspaceTabs.delete(view);
  if (view === "pricing") {
    state.quoteRequest++;
    setQuoteExport();
  }
  if (view === "purchase-orders") resetPurchases();
  if (view === "order-profit") resetOrderProfit();
  const next = view === activeTab ? (tabs[index + 1] ?? tabs[index - 1]) : activeTab;
  byId(`workspace-tab-${next}`).focus({ preventScroll: true });
  if (view === activeTab) openWorkspaceTab(next);
  else renderWorkspaceTabs();
}

function navigate(focusHeading = false) {
  dialogOpenRequest++;
  closeCatalogPicker();
  closePurchaseDatePickers();
  commandPalette.close();
  cancelConfirmation();
  navigation.close();
  const hash = location.hash.slice(1);
  const productRoute = hash.match(/^products\/(?:new(\?from=pricing)?|([1-9]\d*)\/edit)$/);
  const purchaseRoute = hash.match(/^purchase-orders\/(new|[1-9]\d*)$/);
  const labelRoute = hash.match(/^products\/([1-9]\d*)\/labels$/);
  closeFormDialog(purchaseSkuDialog);
  closeFormDialog(productImportDialog);
  const routedView = productRoute ? "product-editor" : purchaseRoute ? "purchase-editor" : labelRoute ? "sku-labels" : null;
  state.view = routedView || (views.has(hash) && !hash.endsWith("-editor") && hash !== "sku-labels" ? hash : "products");
  state.canonicalHash = `#${routedView ? hash.split("?", 1)[0] : state.view}`;
  const navView = productRoute || labelRoute ? "products" : purchaseRoute ? "purchase-orders" : state.view;
  const href = `#${routedView ? hash : navView}`;
  const revisit = activeTab !== navView && workspaceTabs.get(navView)?.href === href;
  if (activeTab === "products" && navView !== "products") {
    skuSorting.cancel();
    refreshImageUploads();
    flushProductDraft();
  }
  if (!workspaceTabs.has("products")) workspaceTabs.set("products", { href: "#products", panel: "products" });
  activeTab = navView;
  workspaceTabs.set(navView, { href, panel: state.view });
  renderWorkspaceTabs();
  notice();
  if (navView === "products" && !revisit) {
    closeProductEditor();
    clearSKULabels();
    if (productRoute) openProductEditor(hash, Number(productRoute[2]) || 0, Boolean(productRoute[1]));
    if (labelRoute) openSKULabels(labelRoute[1]);
  }
  if (navView === "purchase-orders" && !revisit) {
    purchaseState.editorRequest++;
    if (purchaseRoute) openPurchaseEditor(purchaseRoute[1]);
    else setPurchaseExports();
  }
  for (const view of views) {
    const panel = byId(view);
    panel.setAttribute("role", "tabpanel");
    panel.hidden = view !== state.view;
  }
  navigation.setCurrent(navView);
  const heading = byId(`${state.view}-title`);
  document.title = `${heading.textContent} · Farshore 远岸`;
  if (focusHeading) {
    heading.focus({ preventScroll: true });
    window.scrollTo(0, 0);
  }
  render();
  if ((focusHeading || revisit) && ["products", "pricing", "order-profit"].includes(state.view)) refreshProducts();
  if (state.view === "order-profit") clearOrderProfitResult();
  if (state.view === "purchase-orders") loadPurchaseOrders();
  if (state.view === "purchase-editor") refreshProducts();
  if (state.view === "markets") refreshPendingFixedFees();
  if (state.view === "rates") refreshRates();
  if (state.view === "shipping-mark") loadShippingMarks();
  if (state.view === "mcp") updateMCP();
}

function setProducts(products) {
  state.products = products;
  productExportError = "";
  purchaseState.catalogDirty = true;
}

function setCategories(categories) {
  state.categories = categories;
  if (!productForm.hidden) renderProductCategories(productForm.elements.categoryId.value);
}

async function refreshCategories() {
  const sequence = ++state.categoryRequest;
  let previous, categories;
  // A local edit can race an import. Read both changes together before replacing the list.
  do {
    previous = state.categories;
    categories = await request("/categories");
    if (workspace.hidden || sequence !== state.categoryRequest) return;
  } while (previous !== state.categories);
  setCategories(categories.sort(categorySort));
  if (state.view === "categories") renderCategories();
}

async function refreshProducts(imported = 0) {
  await productMutation;
  const sequence = ++state.productRequest;
  try {
    const [products] = await Promise.all([
      request("/products?summary=1"), imported ? refreshCategories() : null,
    ]);
    if (workspace.hidden || sequence !== state.productRequest) return;
    if (!imported && JSON.stringify(products) === JSON.stringify(state.products)) return;
    if (archiveSelection.size) {
      const missing = new Set(archiveSelection);
      for (const { id } of products) missing.delete(id);
      for (const id of missing) archiveSelection.delete(id);
    }
    setProducts(products);
    if (state.view === "order-profit") clearOrderProfitResult();
    if (["products", "categories", "pricing", "order-profit", "purchase-editor"].includes(state.view)) render();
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
  if (state.view === "purchase-editor" && !purchaseForm.hidden && purchaseState.catalogDirty) updatePurchaseCatalog();
  if (state.view === "rates") renderRates();
}

function renderShippingMarks() {
  const { items } = shippingMarkState;
  flushSync(() => shippingMarkTableRoot.render(items.size ? createElement(ShippingMarkTable, { items: [...items.values()] }) : null));
  byId("shipping-mark-count").textContent = `${numbers.format(items.size)} 项`;
  byId("shipping-mark-table").hidden = !items.size;
  byId("shipping-mark-empty").hidden = Boolean(items.size);
  byId("add-shipping-mark").disabled = false;
  byId("shipping-mark-retry").hidden = true;
  alertMessage(byId("shipping-mark-status"));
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
  alertMessage(status, "正在读取唛头…", "loading");
  try {
    const items = await request(shippingMarksPath);
    if (!current()) return;
    shippingMarkState.items.clear();
    for (const item of items) shippingMarkState.items.set(item.id, item);
    syncPurchaseMarks();
    renderShippingMarks();
    return true;
  } catch (error) {
    if (!current()) return;
    alertMessage(status, error.message, "destructive");
    byId("shipping-mark-retry").hidden = false;
  }
}

function renderMCP() {
  const { source, token, pendingMethod, failed } = mcpState;
  const busy = Boolean(pendingMethod);
  const readFailed = failed && !busy;
  const managed = source === "managed";
  const fromEnvironment = source === "environment";
  const status = byId("mcp-state");
  const variant = managed || fromEnvironment ? "success" : "secondary";
  status.dataset.variant = variant;
  status.className = badgeProps({ variant }).className;
  status.textContent = source === "disabled" ? "未启用" : source ? "已启用" : readFailed ? "读取失败" : "读取中";
  const descriptions = {
    disabled: "生成一个 token 即可启用 MCP。",
    managed: "远岸正在使用网页生成的 token。重新生成会让旧 token 立即失效。",
    environment: "当前凭据来自服务器的 MCP_TOKEN 环境变量。请从部署配置获取或更换 token。",
  };
  byId("mcp-state-description").textContent = descriptions[source] || (readFailed ? "无法获取当前配置。" : "正在读取 MCP 状态。");
  const generate = byId("mcp-generate");
  generate.hidden = !source || fromEnvironment;
  generate.disabled = busy;
  setButtonBusy(generate, pendingMethod === "POST");
  byId("mcp-generate-label").textContent = managed ? "重新生成 token" : "生成并启用";
  const revoke = byId("mcp-revoke");
  revoke.hidden = !managed;
  revoke.disabled = busy;
  setButtonBusy(revoke, pendingMethod === "DELETE");
  const retry = byId("mcp-retry");
  retry.hidden = !failed;
  retry.disabled = busy;
  setButtonBusy(retry, pendingMethod === "GET" && failed);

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
  if (mcpState.pendingMethod) return;
  const sequence = ++mcpState.sequence;
  mcpState.pendingMethod = method;
  notice();
  renderMCP();
  try {
    const result = await request(method === "GET" ? "/mcp/config" : "/mcp/token", { method });
    if (sequence !== mcpState.sequence) return;
    mcpState.failed = false;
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
      mcpState.pendingMethod = "";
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
    if (state.view === "mcp") notifySuccess("已复制到剪贴板。");
  } catch {
    if (state.view === "mcp") notice("无法访问剪贴板，请选中文本后手动复制。", true);
  }
}

function renderProducts() {
  const upload = byId("import-products");
  upload.disabled = Boolean(archiveAction);
  setButtonBusy(upload, archiveAction === "import");
  if (workspace.hidden) return;
  catalogRoot ??= createRoot(byId("catalog"));
  catalogRoot.render(createElement(Catalog, {
    imageURL,
    products: state.products,
    categories: state.categories,
    marketCount: state.markets.length,
    selection: new Set(archiveSelection),
    archiveAction,
    exportError: productExportError,
    onSelect(ids, checked) {
      productExportError = "";
      for (const id of ids) {
        if (checked) archiveSelection.add(id);
        else archiveSelection.delete(id);
      }
      renderProducts();
    },
    onClearSelection() {
      productExportError = "";
      archiveSelection.clear();
      renderProducts();
    },
    onExport: transferProducts,
    onCopy: copyProduct,
    onQuote(id, query) {
      state.selectedProduct = id;
      state.quoteQuery = query;
      location.hash = "pricing";
    },
  }));
}

async function transferProducts(archive) {
  if (archiveAction || (!archive && !archiveSelection.size)) return;
  const ids = archive ? null : [...archiveSelection];
  archiveAction = archive ? "import" : "export";
  productExportError = "";
  toast.dismiss(productExportToast);
  notice();
  renderProducts();
  try {
    if (archive) {
      const { created, overwritten, skipped, imported } = await request("/products/import", { method: "POST", body: archive });
      if (workspace.hidden) return;
      notice(`导入完成：新增 ${created} 个，覆盖 ${overwritten} 个，跳过 ${skipped} 个。`);
      if (imported) await refreshProducts(imported);
    } else {
      const blob = await request("/products/export", { method: "POST", body: { ids } }, "blob");
      if (workspace.hidden) return;
      downloadBlob(blob, `farshore-products-${ids.length}.zip`);
      toast.success(`已生成包含 ${ids.length} 个商品的 ZIP，可在另一台设备的「商品档案」中导入。`, { id: productExportToast });
    }
  } catch (error) {
    if (workspace.hidden) return;
    if (archive) {
      notice(error.message, true);
      return;
    }
    const message = error.status ? error.message : "导出失败，请检查网络连接后重试。";
    if (state.view === "products" && ids.length === archiveSelection.size && ids.every((id) => archiveSelection.has(id))) {
      productExportError = message;
    } else {
      toast.error(message, { id: productExportToast });
    }
  } finally {
    archiveAction = "";
    renderProducts();
  }
}

function renderCategories() {
  categoriesRoot.render(createElement(CategoryList, { categories: state.categories, products: state.products }));
}

function renderMarkets() {
  marketTableRoot.render(state.markets.length ? createElement(MarketTable, { markets: state.markets }) : null);
  byId("market-count").textContent = `${numbers.format(state.markets.length)} 项`;
  byId("market-table").hidden = !state.markets.length;
  byId("markets-empty").hidden = Boolean(state.markets.length);
}

function renderRates() {
  rateTableRoot.render(createElement(RateTable, { rates: state.rates }));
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

function offerQuoteExport(id, revision) {
  setQuoteExport(`/products/${id}/quotes.csv?revision=${revision}`, `farshore-quotes-${id}.csv`);
}

function renderPricing() {
  const item = state.products.find((product) => product.id === state.selectedProduct) || state.products[0];
  if (item?.skus.length) offerQuoteExport(item.id, item.revision);
  else setQuoteExport();
  byId("pricing-empty").hidden = Boolean(item);
  byId("pricing-content").hidden = !item;
  if (!item) {
    closeCatalogPicker();
    state.selectedProduct = 0;
    state.quoteRequest++;
    return;
  }
  if (state.selectedProduct !== item.id) state.quoteQuery = "";
  state.selectedProduct = item.id;
  const choices = quoteChoices(item);
  quoteProduct.replaceChildren(...state.products.map((product) => new Option(product.name, product.id)));
  quoteProduct.value = item.id;
  quoteSKU.replaceChildren(...choices.map(({ title, query }) => new Option(title, query)));
  if (state.quoteQuery) quoteSKU.value = state.quoteQuery;
  quoteSKU.disabled = !choices.length;
  catalogPicker(quoteProduct).render();
  catalogPicker(quoteSKU).render();
  if (!quoteSKU.value) {
    state.quoteRequest++;
    byId("quote-results").hidden = true;
    alertMessage(byId("quote-status"), choices.length ? "商品规格已更新，请重新选择 SKU" : "该商品没有可报价的 SKU");
    return;
  }
  state.quoteQuery = quoteSKU.value;
  loadQuotes(item.id, state.quoteQuery);
}

async function loadQuotes(id, query, refresh = false) {
  const sequence = ++state.quoteRequest;
  const status = byId("quote-status");
  const results = byId("quote-results");
  if (!refresh) {
    results.hidden = true;
    alertMessage(status, "正在计算报价…", "loading");
  }
  results.setAttribute("aria-busy", "true");
  try {
    const { revision, cartonCbm, unitsPerCarton, purchaseCost, quotes } = await request(`/products/${id}/quotes?${query}`);
    if (sequence !== state.quoteRequest) return;
    byId("quote-cbm").textContent = numbers.format(cartonCbm);
    byId("quote-units").textContent = unitsPerCarton > 0 ? numbers.format(unitsPerCarton) : "—";
    byId("quote-purchase").textContent = numbers.format(purchaseCost);
    flushSync(() => quoteTableRoot.render(quotes.length ? createElement(QuoteTable, { quotes, productId: id }) : null));
    // A background quote can be newer than the catalog used to fill the picker.
    if (quotes.length) offerQuoteExport(id, revision);
    else setQuoteExport();
    byId("no-profiles").hidden = Boolean(quotes.length);
    byId("quote-table").hidden = !quotes.length;
    results.hidden = false;
    alertMessage(status);
  } catch (error) {
    if (sequence === state.quoteRequest) {
      alertMessage(status, error.message, "destructive");
      if (error.status === 409) {
        results.hidden = true;
        refreshProducts();
      }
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

// Purchase snapshots identify a SKU by product and code, even when legacy codes repeat.
function purchaseSKUChoices({ skus }) {
  if (skus.length < 2) return skus;
  const firstByCode = new Map();
  for (const sku of skus) {
    if (!firstByCode.has(sku.code)) firstByCode.set(sku.code, sku);
  }
  return firstByCode.size === skus.length ? skus : [...firstByCode.values()];
}

function renderLineSKUs(line, selectSingle = false) {
  const productId = Number(line.querySelector('[name="productId"]').value);
  const item = state.products.find((product) => product.id === productId);
  const select = line.querySelector('[name="skuCode"]');
  const options = [new Option(item ? "选择 SKU" : "先选择商品", "")];
  if (item && line.classList.contains("profit-line")) {
    for (const { title, query } of quoteChoices(item)) options.push(new Option(title, query));
  } else if (item) {
    select.dataset.revision = item.revision;
    for (const sku of purchaseSKUChoices(item)) {
      const option = new Option(skuOptionText(sku), sku.code);
      option.dataset.unitsPerCarton = sku.unitsPerCarton;
      options.push(option);
    }
  }
  replaceSelectOptions(select, options);
  select.disabled = !item;
  if (selectSingle && options.length === 2) select.selectedIndex = 1;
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

function mountLineCatalog(line) {
  for (const select of line.querySelectorAll(lineCatalogFields)) {
    const options = select.name === "productId" ? productPickerOptions : skuPickerOptions;
    mountCatalogPicker(select, { ...options, allowClear: true });
  }
}

function refreshLinePickers(line) {
  for (const select of line.querySelectorAll(lineCatalogFields)) catalogPicker(select).render();
}

function mountEditorLines(entries, className, Contents) {
  const lines = entries.map(() => {
    const line = node("div", undefined, className);
    line.setAttribute("role", "group");
    editorLineRoots.set(line, createRoot(line));
    return line;
  });
  flushSync(() => lines.forEach((line, index) => {
    editorLineRoots.get(line).render(createElement(Contents, entries[index]));
  }));
  return lines;
}

function removeEditorLine(line) {
  for (const select of line.querySelectorAll(lineCatalogFields)) catalogPicker(select).unmount();
  editorLineRoots.get(line).unmount();
  editorLineRoots.delete(line);
  line.remove();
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
  const [line] = mountEditorLines([null], "profit-line", ProfitLineContents);
  renderLineCatalog(line);
  profitLines.append(line);
  flushSync(() => mountLineCatalog(line));
  updateProfitLineControls();
  return line;
}

function renderOrderProfit() {
  const hasSKUs = state.products.some((item) => item.skus.length);
  byId("order-profit-empty").hidden = hasSKUs;
  profitForm.hidden = !hasSKUs;
  if (!hasSKUs) {
    closeCatalogPicker();
    return;
  }
  replaceSelectOptions(profitForm.elements.currency, state.rates.map((rate) => new Option(rate.currency)), "CNY");
  replaceSelectOptions(profitForm.elements.marketId, [
    new Option("仅计采购成本", ""),
    ...state.markets.map((market) => new Option(`${market.name} / ${market.platform}`, market.id)),
  ]);
  if (!profitLines.children.length) {
    addProfitLine();
    return;
  }
  let selectionLost = false;
  for (const line of profitLines.children) {
    const sku = line.querySelector('[name="skuCode"]');
    const previous = sku.value;
    renderLineCatalog(line);
    refreshLinePickers(line);
    if (previous && !sku.value) {
      selectionLost = true;
      catalogPicker(sku.disabled ? line.querySelector('[name="productId"]') : sku).invalidate();
    }
  }
  if (selectionLost) alertMessage(byId("profit-status"), "商品档案已更新，请重新选择标记的商品或 SKU", "destructive");
}

function profitItem(line) {
  const selection = new URLSearchParams(line.querySelector('[name="skuCode"]').value);
  const item = {
    productId: Number(line.querySelector('[name="productId"]').value),
    skuCode: selection.get("sku"),
    quantity: line.querySelector('[name="quantity"]').valueAsNumber,
  };
  if (selection.has("skuNumber")) {
    item.skuNumber = Number(selection.get("skuNumber"));
    item.revision = Number(selection.get("revision"));
  }
  return item;
}

function clearOrderProfitResult() {
  profitRequest++;
  calculateProfit.disabled = false;
  setButtonBusy(calculateProfit, false);
  byId("profit-result").hidden = true;
  alertMessage(byId("profit-status"));
  for (const amount of profitLines.querySelectorAll("[data-profit-unit], [data-profit-subtotal]")) {
    amount.textContent = "—";
  }
}

function resetOrderProfit() {
  profitForm.reset();
  profitForm.elements.currency.value = "CNY";
  profitForm.elements.marketId.value = "";
  for (const line of [...profitLines.children]) removeEditorLine(line);
  clearOrderProfitResult();
}

function showOrderProfit(result, currency) {
  const money = moneyFormats[2];
  const { display } = result;
  byId("profit-received").textContent = money.format(display.receivedCny);
  byId("profit-cost").textContent = money.format(display.totalCostCny);
  byId("profit-amount").textContent = money.format(display.profitCny);
  byId("profit-total").classList.toggle("positive", result.profitCny > 0);
  byId("profit-total").classList.toggle("negative", result.profitCny < 0);
  const { source, stale } = result.rateInfo;
  byId("profit-rate").hidden = currency === "CNY";
  byId("profit-rate-text").textContent =
    `1 ${currency} = ${numbers.format(result.exchangeRate)} CNY · ${quoteRateSources[source]}`;
  byId("profit-rate-warning").hidden = !stale;
  result.items.forEach(({ display: amounts }, index) => {
    const line = profitLines.children[index];
    line.querySelector("[data-profit-unit]").textContent = `${numbers.format(amounts.unitCostCny)} CNY`;
    line.querySelector("[data-profit-subtotal]").textContent = `${money.format(amounts.subtotalCny)} CNY`;
  });
  byId("profit-result").hidden = false;
}

function setPurchaseExports(key, revision) {
  const number = key ? purchaseNumber(key) : "";
  setLabelExport(key ? `${purchaseListPath}/${key}/labels.xlsx?revision=${revision}` : undefined, `${number}-labels.xlsx`);
  setCustomsExport(key ? `${purchaseListPath}/${key}/customs.xlsx?revision=${revision}` : undefined, `${number}-customs.xlsx`);
  byId("purchase-export-actions").hidden = !key;
}

function renderPurchaseList() {
  const show = purchaseState.items.length > 0 || purchaseSelection.size > 0;
  purchaseTableRoot.render(show ? createElement(PurchaseTable, {
    items: purchaseState.items,
    selection: new Set(purchaseSelection),
    exporting: Boolean(purchaseState.exportController),
    exportError: purchaseState.exportError,
    onSelect(ids, checked) {
      purchaseState.exportError = "";
      for (const id of ids) {
        if (checked) purchaseSelection.add(id);
        else purchaseSelection.delete(id);
      }
      renderPurchaseList();
    },
    onClearSelection() {
      purchaseState.exportError = "";
      purchaseSelection.clear();
      if (!purchaseState.items.length) purchaseFilters.elements.q.focus();
      renderPurchaseList();
    },
    onExport: exportSelectedPurchaseCustoms,
  }) : null);
  if (byId("purchase-list-status").hidden && byId("purchase-list-error").hidden) {
    byId("purchase-table").hidden = !show;
  }
}

async function exportSelectedPurchaseCustoms() {
  if (purchaseState.exportController || !purchaseSelection.size) return;
  const ids = [...purchaseSelection];
  const controller = new AbortController();
  const { signal } = controller;
  purchaseState.exportController = controller;
  purchaseState.exportError = "";
  renderPurchaseList();
  try {
    const blob = await request(`${purchaseListPath}/customs.xlsx`, { method: "POST", body: { ids }, signal }, "blob");
    if (!signal.aborted && !workspace.hidden) downloadBlob(blob, `farshore-customs-${ids.length}.xlsx`);
  } catch (error) {
    if (!signal.aborted && !workspace.hidden) {
      const reason = error.status ? error.message : "请检查网络连接后重试";
      purchaseState.exportError = `导出失败，${reason}`;
    }
  } finally {
    if (purchaseState.exportController === controller) {
      purchaseState.exportController = null;
      renderPurchaseList();
    }
  }
}

function resetPurchases() {
  setPurchaseExports();
  purchaseState.exportController?.abort();
  purchaseSelection.clear();
  purchaseState.listRequest++;
  purchaseState.editorRequest++;
  Object.assign(purchaseState, { offset: 0, filters: "", order: null, items: [], exportController: null, exportError: "" });
  purchaseFilters.reset();
  purchaseForm.reset();
  closeFormDialog(purchaseSkuDialog);
  purchaseForm.hidden = true;
  setButtonBusy(byId("save-purchase"), false);
  clearPurchaseLines();
  purchaseTableRoot.render(null);
}

async function loadPurchaseOrders() {
  const sequence = ++purchaseState.listRequest;
  const status = byId("purchase-list-status");
  const alert = byId("purchase-list-error");
  byId("purchase-table").hidden = true;
  byId("purchase-empty").hidden = true;
  purchasePages.hidden = true;
  message(alert);
  status.hidden = false;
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
    purchaseState.items = result.items;
    status.hidden = true;
    flushSync(() => {
      renderPurchaseList();
      purchasePagesRoot.render(offset || result.hasMore ? createElement(Pagination, {
        label: "采购单分页",
        status: `第 ${offset / purchasesPerPage + 1} 页`,
        hasPrevious: offset > 0,
        hasNext: result.hasMore,
        onPrevious: () => changePurchasePage(-1),
        onNext: () => changePurchasePage(1),
      }) : null);
    });
    byId("purchase-empty").hidden = Boolean(result.items.length);
    byId("purchase-empty-title").textContent = filters ? "没有符合条件的采购单" : "还没有采购单";
    purchasePages.hidden = !offset && !result.hasMore;
  } catch (error) {
    if (sequence === purchaseState.listRequest && state.view === "purchase-orders" && !workspace.hidden) {
      status.hidden = true;
      message(alert, error.message);
    }
  }
}

function changePurchasePage(direction) {
  purchaseState.offset += direction * purchasesPerPage;
  loadPurchaseOrders();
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

function syncPurchaseMarks() {
  shippingMarkState.itemsVersion++;
  if (workspaceTabs.get("purchase-orders")?.panel === "purchase-editor" && !purchaseForm.hidden) {
    const select = purchaseForm.elements.shippingMarkId;
    renderPurchaseMarks(shippingMarkState.items.values(), select.value, select.selectedOptions[0]?.dataset.revision);
  }
}

function renderPurchaseMarks(marks, selected, revision) {
  const select = purchaseForm.elements.shippingMarkId;
  const saved = purchaseState.order?.shippingMark;
  select.replaceChildren(new Option("不使用唛头", "0"));
  if (saved) select.add(new Option(`${saved.name}（单据已保存）`, "saved"));
  for (const mark of marks) {
    if (saved && saved.id === mark.id && saved.name === mark.name && saved.text === mark.text) continue;
    const option = new Option(mark.name, mark.id);
    option.dataset.revision = mark.revision;
    select.add(option);
  }
  select.value = selected;
  if (revision && select.selectedOptions[0]?.dataset.revision !== revision) select.value = "";
  const error = select.value ? "" : "唛头已变更或删除，请重新选择";
  select.setCustomValidity(error);
  if (error) {
    const missing = new Option(error, "");
    missing.disabled = true;
    missing.hidden = true;
    select.prepend(missing);
    select.value = "";
  }
}

async function openPurchaseEditor(key) {
  const sequence = purchaseState.editorRequest;
  const status = byId("purchase-load-status");
  const isNew = key === "new";
  setPurchaseExports();
  purchaseForm.hidden = true;
  setButtonBusy(byId("save-purchase"), false);
  purchaseForm.reset();
  clearPurchaseLines();
  purchaseState.order = null;
  byId("purchase-fields").disabled = false;
  byId("purchase-editor-title").textContent = isNew ? "新建采购单" : `采购单 ${purchaseNumber(key)}`;
  alertMessage(byId("purchase-form-status"));
  alertMessage(status, "正在读取采购信息…", "loading");
  try {
    const markVersion = shippingMarkState.itemsVersion;
    const [item, marks] = await Promise.all([isNew ? null : request(`${purchaseListPath}/${key}`), request(shippingMarksPath)]);
    if (sequence !== purchaseState.editorRequest) return;
    purchaseState.order = item;
    const currentMarks = markVersion === shippingMarkState.itemsVersion ? marks : shippingMarkState.items.values();
    renderPurchaseMarks(currentMarks, item?.shippingMark ? "saved" : "0");
    if (item?.lines.length) {
      setPurchaseExports(key, item.revision);
    }
    purchaseForm.elements.date.value = item?.date || localPurchaseDate();
    fillForm(purchaseForm, item || {}, ["supplier", "notes"]);
    purchaseLines.append(...createPurchaseLines(item?.lines || []));
    updatePurchaseCatalog();
    purchaseForm.hidden = false;
    alertMessage(status);
  } catch (error) {
    if (sequence === purchaseState.editorRequest) alertMessage(status, error.message, "destructive");
  }
}

function createPurchaseLines(entries) {
  const lines = mountEditorLines(entries, "purchase-line", PurchaseLineContents);
  lines.forEach((line, index) => {
    const entry = entries[index];
    if (entry.number) {
      line.dataset.number = entry.number;
      line.dataset.productId = entry.productId || "";
      line.dataset.productName = entry.productName;
      line.dataset.skuCode = entry.skuCode;
      line.dataset.unitsPerCarton = entry.unitsPerCarton;
    } else {
      renderLineCatalog(line, entry.productId, entry.skuCode);
      mountLineCatalog(line);
      prefillPurchasePrice(line);
    }
  });
  return lines;
}

function purchaseLineRows() {
  return Array.from(purchaseLines.querySelectorAll(".purchase-line"));
}

function clearPurchaseLines() {
  for (const line of purchaseLineRows()) removeEditorLine(line);
  purchaseLines.replaceChildren();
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
    const name = product.selectedOptions[0]?.label ?? "";
    for (const option of catalog.querySelector('[name="skuCode"]').options) {
      option.disabled = !option.selected && inOrder(product.value, name, option.value);
    }
    refreshLinePickers(catalog);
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
  for (const catalog of purchaseLines.querySelectorAll(".purchase-catalog")) renderLineCatalog(catalog);
  updatePurchaseLineControls();
  if (isFormDialogOpen(purchaseSkuDialog)) renderPurchaseSkuOptions();
  purchaseState.catalogDirty = false;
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
    remove.hidden = count === 1 && !hasCatalog && Boolean(line.dataset.number);
    remove.setAttribute("aria-label", `移除第 ${index + 1} 行 SKU`);
  });
  updatePurchaseSkuChoices(rows);
  updatePurchaseTotal();
}

function updatePurchaseTotal() {
  let total = 0n;
  let totalKnown = true;
  let cartons = 0;
  let packingKnown = true;
  for (const line of purchaseLineRows()) {
    const quantity = line.querySelector('[name="quantity"]');
    const quantityValid = quantity.validity.valid;
    const sku = line.dataset.number ? null : line.querySelector('[name="skuCode"]');
    const perCarton = Number(sku ? sku.selectedOptions[0]?.dataset.unitsPerCarton : line.dataset.unitsPerCarton);
    const count = perCarton > 0 && quantityValid ? Math.ceil(quantity.valueAsNumber / perCarton) : 0;
    line.querySelector("[data-purchase-cartons]").textContent = perCarton > 0
      ? `${perCarton} 件/箱 · ${count || "—"} 箱` : "装箱数待确认";
    cartons += count;
    if (!count) packingKnown = false;
    const price = line.querySelector('[name="unitPrice"]');
    const subtotal = line.querySelector("[data-purchase-subtotal]");
    if ((sku && !sku.value) || !quantityValid || !price.validity.valid) {
      totalKnown = false;
      subtotal.textContent = "—";
      continue;
    }
    const units = BigInt(Math.round(price.valueAsNumber * 10000));
    const cents = (BigInt(quantity.valueAsNumber) * units + 50n) / 100n;
    total += cents;
    subtotal.textContent = purchaseMoney(cents);
  }
  byId("purchase-total").textContent = totalKnown ? purchaseMoney(total) : "—";
  byId("purchase-cartons").textContent = packingKnown ? `合计 ${numbers.format(cartons)} 箱` : "总箱数待确认";
}

// Round the catalog cost directly so decimal ties such as 0.00015 round up to 0.0002.
const purchasePriceFormat = new Intl.NumberFormat("en-US", { useGrouping: false, maximumFractionDigits: 4 });

function prefillPurchasePrice(line) {
  const id = Number(line.querySelector('[name="productId"]').value);
  const code = line.querySelector('[name="skuCode"]').value;
  const sku = state.products.find((item) => item.id === id)?.skus.find((item) => item.code === code);
  line.querySelector('[name="unitPrice"]').value = sku ? purchasePriceFormat.format(sku.cost) : "";
}

function renderPurchaseSkuOptions() {
  const rows = purchaseLineRows();
  const inOrder = purchaseSkuMatcher(rows);
  const groups = state.products.filter(({ skus }) => skus.length).map((product) => ({
    product,
    options: purchaseSKUChoices(product).map((sku) => ({
      sku, productId: product.id, key: `${product.id}:${sku.code}`, disabled: inOrder(product.id, product.name, sku.code),
    })),
  }));
  purchaseSkuRoot.render(createElement(PurchaseSkuPicker, {
    groups, capacity: maxPurchaseLines - rows.length, onConfirm: addSelectedPurchaseSkus,
  }));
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
    const sku = line.querySelector('[name="skuCode"]');
    return {
      productId: Number(line.querySelector('[name="productId"]').value),
      skuCode: sku.value, revision: Number(sku.dataset.revision),
      quantity, unitPrice10000,
    };
  });
  const { date, supplier, notes, shippingMarkId } = purchaseForm.elements;
  const body = { date: date.value, supplier: supplier.value, notes: notes.value, revision: item?.revision || 0, lines };
  const mark = shippingMarkId.selectedOptions[0];
  if (mark.dataset.revision) {
    body.shippingMarkId = Number(mark.value);
    body.shippingMarkRevision = Number(mark.dataset.revision);
  } else if (mark.value === "0" && item?.shippingMark) {
    body.shippingMarkId = 0;
  }
  closeCatalogPicker();
  fields.disabled = true;
  const save = byId("save-purchase");
  setButtonBusy(save, true);
  alertMessage(status, "正在保存采购单…", "loading");
  try {
    const result = await request(item ? `${purchaseListPath}/${item.id}` : purchaseListPath, { method: item ? "PUT" : "POST", body });
    if (sequence !== purchaseState.editorRequest) return;
    notifySuccess("采购单已保存");
    const hash = `#purchase-orders/${result.id}`;
    if (activeTab !== "purchase-orders") {
      workspaceTabs.set("purchase-orders", { href: hash, panel: "purchase-editor" });
      purchaseState.editorRequest++;
      openPurchaseEditor(String(result.id));
    } else if (hash === location.hash) navigate();
    else location.hash = hash;
  } catch (error) {
    if (sequence !== purchaseState.editorRequest) return;
    alertMessage(status, error.message, "destructive");
    status.scrollIntoView({ block: "nearest" });
    if (error.status === 409 && error.field === "shippingMarkId") {
      const version = shippingMarkState.itemsVersion;
      const current = () => sequence === purchaseState.editorRequest && version === shippingMarkState.itemsVersion;
      try {
        const marks = await request(shippingMarksPath);
        if (current()) renderPurchaseMarks(marks, "");
      } catch (refreshError) {
        if (current()) {
          alertMessage(status, `所选唛头已变更或删除，列表刷新失败，请重试保存。${refreshError.message}`, "destructive");
          status.scrollIntoView({ block: "nearest" });
        }
      }
    } else if (error.status === 409 && lines.some((line) => !line.number)) await refreshProducts();
  } finally {
    if (sequence === purchaseState.editorRequest) {
      setButtonBusy(save, false);
      fields.disabled = false;
    }
  }
}

function clearSKULabelImages() {
  for (const source of skuLabelURLs) URL.revokeObjectURL(source);
  skuLabelURLs.clear();
  skuLabelRoot.render(null);
  skuLabelOutput.removeAttribute("data-ready");
  printSKULabels.disabled = true;
}

function clearSKULabels() {
  skuLabelRequest++;
  skuLabelItems = undefined;
  skuLabelSelection.replaceChildren();
  clearSKULabelImages();
  byId("sku-label-controls").hidden = true;
  message(byId("sku-label-product"));
  alertMessage(byId("sku-label-status"));
}

function prepareSKULabels(skus) {
  const stems = skus.map(({ code }) => Array.from(code.replace(/[<>:"/\\|?*\p{Cc}]/gu, "_")).slice(0, 48).join(""));
  // Number the whole set on collisions so a single download keeps its original position.
  const numbered = new Set(stems).size < skus.length;
  return skus.map((sku, index) => {
    const title = skuOptionText(sku);
    const stem = numbered ? `${index + 1}-${stems[index]}` : stems[index];
    return { sku, title: numbered ? `${index + 1}. ${title}` : title, filename: `SKU-${stem}.png` };
  });
}

async function openSKULabels(id) {
  const sequence = skuLabelRequest;
  byId("sku-label-back").href = `#products/${id}/edit`;
  const status = byId("sku-label-status");
  alertMessage(status, "正在读取商品 SKU…", "loading");
  try {
    await productMutation;
    if (sequence !== skuLabelRequest) return;
    const item = await request(`/products/${id}`);
    if (sequence !== skuLabelRequest) return;
    message(byId("sku-label-product"), item.name);
    if (!item.skus.length) {
      alertMessage(status, "该商品还没有可打印的 SKU。");
      return;
    }
    skuLabelItems = prepareSKULabels(item.skus);
    skuLabelSelection.replaceChildren(
      new Option(`全部 SKU（${skuLabelItems.length}）`, ""),
      ...skuLabelItems.map(({ title }, index) => new Option(title, index)),
    );
    byId("sku-label-controls").hidden = false;
    renderSKULabels();
  } catch (error) {
    if (sequence !== skuLabelRequest) return;
    alertMessage(status, error.message, "destructive");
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
  if (!skuLabelItems) return;
  const sequence = ++skuLabelRequest;
  const selected = skuLabelSelection.value;
  const items = selected === "" ? skuLabelItems : [skuLabelItems[selected]];
  const status = byId("sku-label-status");
  const fontFamily = getComputedStyle(skuLabelOutput).fontFamily;
  clearSKULabelImages();
  alertMessage(status, "正在生成标签图片…", "loading");
  const pages = [];
  try {
    for (let index = 0; index < items.length; index += skuLabelsPerPage) {
      const batch = items.slice(index, index + skuLabelsPerPage);
      const blobs = await Promise.all(batch.map(({ sku }) => createSKULabelPNG(sku, fontFamily)));
      if (sequence !== skuLabelRequest) return;
      pages.push(batch.map(({ title, filename }, position) => {
        const source = URL.createObjectURL(blobs[position]);
        skuLabelURLs.add(source);
        return { title, source, filename };
      }));
      flushSync(() => skuLabelRoot.render(createElement(SKULabelPages, { pages: [...pages] })));
    }
    await Promise.all(Array.from(skuLabelOutput.querySelectorAll("img"), (image) => image.decode()));
    if (sequence !== skuLabelRequest) return;
    skuLabelOutput.setAttribute("data-ready", "");
    printSKULabels.disabled = false;
    alertMessage(status);
  } catch {
    if (sequence !== skuLabelRequest) return;
    clearSKULabelImages();
    alertMessage(status, "标签图片生成失败，请重新打开标签预览。", "destructive");
  }
}

skuLabelSelection.addEventListener("change", renderSKULabels);
printSKULabels.addEventListener("click", () => window.print());

function renderProductCategories(selected) {
  const select = productForm.elements.categoryId;
  select.replaceChildren(new Option("未分类", 0), ...state.categories.map((entry) => new Option(entry.name, entry.id)));
  select.value = selected;
  const error = select.value ? "" : "原分类不可用，请重新选择";
  select.setCustomValidity(error);
  if (error) {
    // Preserve the missing ID in drafts until the user makes an explicit choice.
    const missing = new Option(error, selected);
    missing.disabled = true;
    missing.hidden = true;
    select.prepend(missing);
    select.value = selected;
  }
}

function prepareProduct(item, draft) {
  skuSorting.cancel();
  const labels = byId("open-sku-labels");
  labels.hidden = !item?.skus.length;
  if (item) labels.href = `#products/${item.id}/labels`;
  productForm.reset();
  clearImages();
  clearSKURows();
  message(byId("product-error"));
  byId("sku-sort-status").textContent = "";
  byId("delete-product").hidden = !item;
  renderProductCategories(draft?.fields?.categoryId ?? item?.categoryId ?? 0);
  fillForm(productForm, item || {}, ["name", "description"]);
  fillLogistics(productLogistics, item?.logistics);
  if (draft) {
    restoreDraftFields(productLogistics, "[data-logistics]", draft.logistics);
    restoreDraftImage(coverUpload, draft.cover);
    const blocks = appendSKUs(draft.skus.map(() => ({})));
    blocks.forEach((block, index) => {
      const sku = draft.skus[index];
      restoreDraftFields(block, "[data-sku], [data-logistics]", sku.fields);
      restoreDraftImage(block.querySelector("[data-image-upload]"), sku.image);
    });
  } else {
    const coverId = item?.images[0];
    if (coverId) setProductImage(coverUpload, { id: coverId, url: imageURL(coverId) });
    appendSKUs(item?.skus || [{}]);
  }
}

function showShippingMarkConflict(latest) {
  byId("shipping-mark-conflict").hidden = !latest;
  if (!latest) return;
  byId("shipping-mark-latest-name").textContent = latest.name;
  byId("shipping-mark-latest-text").textContent = latest.text.trim() ? latest.text : "（空白唛头）";
  shippingMarkForm.querySelector(".dialog-body").scrollTop = 0;
}

function prepareShippingMark(item, draft) {
  shippingMarkState.editing = item || null;
  fillForm(shippingMarkForm, item || {}, ["name", "text"]);
  byId("shipping-mark-dialog-title").textContent = item ? "编辑唛头" : "添加唛头";
  byId("delete-shipping-mark").hidden = !item;
  byId("save-shipping-mark").hidden = false;
  message(byId("shipping-mark-error"));
  showShippingMarkConflict(item && draft && draft.revision !== item.revision ? item : null);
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
  return categoryForm.elements.name;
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

function initializeSKURow(block, entry) {
  for (const field of block.querySelectorAll("[data-sku]")) {
    const value = entry[field.dataset.sku] ?? "";
    if (field.dataset.sku === "notes") {
      fillSKUNote(field, value);
    } else {
      field.value = value;
    }
  }
  fillLogistics(block.querySelector("[data-sku-logistics]"), entry.overrides);
  const upload = block.querySelector("[data-image-upload]");
  mountImageUpload(upload);
  if (entry.imageId) {
    setProductImage(upload, { id: entry.imageId, url: imageURL(entry.imageId) });
  }
  skuSorting.register(block);
}

function appendSKUs(entries) {
  const rows = entries.slice(0, 100 - skuRows.length).map(() => ({
    id: ++skuRowId, element: createRef(), disclosure: createRef(),
  }));
  skuRows.push(...rows);
  renderSKURows();
  return rows.map(({ element }, index) => {
    initializeSKURow(element.current, entries[index]);
    return element.current;
  });
}

function renderSKURows() {
  flushSync(() => skuTableRoot.render(createElement(SKUTable, { rows: skuRows })));
  byId("add-sku").disabled = skuRows.length >= 100;
  byId("sku-sort-help").hidden = skuRows.length <= 1;
}

function moveSKU(block, before) {
  const from = skuRows.findIndex((row) => row.element.current === block);
  const [moved] = skuRows.splice(from, 1);
  const destination = before ? skuRows.findIndex((row) => row.element.current === before) : skuRows.length;
  skuRows.splice(destination, 0, moved);
  renderSKURows();
  skuSorting.refresh();
  markProductDraftDirty();
  byId("sku-sort-status").textContent = `已将 SKU 移到第 ${destination + 1} 项，共 ${skuRows.length} 项。`;
}

function setSKUOverridesOpen(block, open) {
  const row = skuRows.find(({ element }) => element.current === block);
  flushSync(() => row.disclosure.current.setOpen(open));
}

function disposeSKURow(block) {
  skuSorting.unregister(block);
  const upload = block.querySelector("[data-image-upload]");
  setProductImage(upload);
  imageUploads.get(upload).root.unmount();
  imageUploads.delete(upload);
}

function clearSKURows() {
  for (const row of skuRows) disposeSKURow(row.element.current);
  skuRows.length = 0;
  renderSKURows();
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
  const control = imageUploads.get(upload);
  control.error = "";
  refreshImageUpload(upload, control);
}

function isFileDrag(event) {
  const transfer = event.dataTransfer;
  return transfer && (transfer.files.length > 0 || Array.from(transfer.types).includes("Files"));
}

function mountImageUpload(upload) {
  imageUploads.set(upload, { root: createRoot(upload), version: 0, error: "" });
  setProductImage(upload);
}

function canEditProduct() {
  return state.view === "product-editor" && !productForm.hidden && !productForm.inert &&
    !productForm.dataset.busy && !workspace.hidden;
}

function refreshImageUpload(upload, control) {
  const version = ++control.version;
  const current = () => control.version === version && imageUploads.get(upload) === control && canEditProduct();
  const onError = (error) => {
    if (!current()) return;
    control.error = error;
    refreshImageUpload(upload, control);
  };
  control.root.render(createElement(ProductImageUpload, {
    label: upload.dataset.imageUpload,
    cover: upload === coverUpload,
    image: state.productImages.get(upload),
    error: control.error,
    disabled: Boolean(productForm.dataset.busy),
    onError,
    onSelect(file) {
      if (!current()) return;
      if (productImageBytes(upload) + file.size > maxProductImageBytes) {
        onError("本次新图片总量最多 48 MiB，请先移除其他图片");
        return;
      }
      setProductImage(upload, { file, url: URL.createObjectURL(file) });
      markProductDraftDirty();
    },
    onRemove() {
      if (!current()) return;
      setProductImage(upload);
      markProductDraftDirty();
    },
  }));
}

function refreshImageUploads() {
  for (const [upload, control] of imageUploads) refreshImageUpload(upload, control);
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
  return marketForm.elements.name;
}

function prepareRate(rate, draft) {
  rateForm.reset();
  message(byId("rate-error"));
  byId("rate-dialog-title").textContent = rate ? `编辑 ${rate.currency} 汇率` : "添加币种";
  fillForm(rateForm, rate || {}, ["currency", "manualRate"]);
  rateForm.elements.currency.readOnly = Boolean(rate);
  rateAutoSync = draft?.fields?.autoSync ?? rate?.autoSync ?? true;
  renderRateAutoSync();
  return rate ? rateForm.elements.manualRate : rateForm.elements.currency;
}

function fillForm(form, values, names) {
  for (const name of names) form.elements.namedItem(name).value = values[name] ?? "";
}

function fillLogistics(container, values = {}) {
  for (const field of container.querySelectorAll("[data-logistics]")) {
    const [key, dimension] = field.dataset.logistics.split(".");
    field.value = (dimension ? values[key]?.[dimension] : values[key]) ?? "";
  }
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

async function draftTransaction(mode, action) {
  const database = await openDraftDatabase();
  return new Promise((resolve, reject) => {
    const transaction = database.transaction("dialogDrafts", mode);
    const request = action(transaction.objectStore("dialogDrafts"));
    transaction.oncomplete = () => resolve(request?.result);
    transaction.onabort = () => reject(transaction.error);
  });
}

function workspaceDraftKey(key) {
  return `${workspaceId}:${key}`;
}

function saveDraft(key, value) {
  return draftTransaction("readwrite", (store) => {
    const request = value === undefined ? store.delete(key) : store.put(value, key);
    // During pagehide the page may close before request events trigger auto-commit.
    store.transaction.commit();
    return request;
  });
}

function loadDraft(key) {
  if (unsavedDrafts.has(key)) return unsavedDrafts.get(key);
  return draftTransaction("readonly", (store) => store.get(key)).catch(() => undefined);
}

async function loadFormDrafts(keys, name, current) {
  const scoped = keys.map(workspaceDraftKey);
  const read = () => Promise.all(scoped.map(loadDraft));
  if (scoped.some((key) => unsavedDrafts.has(key))) return read();

  // Read the pair in one snapshot. Leave photos in legacy drafts untouched until confirmation.
  let saved, legacy;
  try {
    await draftTransaction("readonly", (store) => {
      saved = scoped.map((key) => store.get(key));
      legacy = keys.map((key) => store.getKey(key));
    });
  } catch {
    return [];
  }
  const drafts = saved.map((request) => request.result);
  if (drafts.some(Boolean) || !legacy.some((request) => request.result) || !current() || hasModal()) return drafts;
  const restore = await confirmAction({
    title: name ? `为「${name}」恢复旧版草稿？` : "恢复旧版草稿？",
    description: "旧版草稿未记录所属数据库。恢复后仅在当前库中可用，仍需手动保存。取消会保留原稿。",
    action: "恢复草稿", destructive: false,
  });
  if (!current()) return drafts;
  if (!restore) return read();

  try {
    // Move the draft and its conflict backup together. add() aborts the move if another tab wrote first.
    await draftTransaction("readwrite", (store) => {
      for (const key of keys) {
        const source = store.get(key);
        source.onsuccess = () => {
          if (!source.result) return;
          store.add(source.result, workspaceDraftKey(key));
          store.delete(key);
        };
      }
    });
  } catch {
    throw new Error("未能恢复旧版草稿，请重新打开表单后重试");
  }
  return read();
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
  const url = image.file ? URL.createObjectURL(image.file) : imageURL(image.id);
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

async function loadProductVersion(editor) {
  const [item] = await Promise.all([
    editor.id ? request(`/products/${editor.id}`).catch((error) => { if (error.status !== 404) throw error; }) : null,
    refreshCategories(),
  ]);
  return item;
}

async function openProductEditor(hash, id, fromPricing) {
  const returnHref = fromPricing ? "#pricing" : "#products";
  const formKey = `product-dialog:${id || "new"}`;
  const key = workspaceDraftKey(formKey);
  const editor = { hash, id, returnHref, key, draftKey: key, backupKey: `${key}:conflict`, timer: null };
  productEditor = editor;
  const back = byId("product-back");
  back.href = byId("product-cancel").href = returnHref;
  back.querySelector("span").textContent = fromPricing ? "返回商品定价" : "返回商品档案";
  byId("product-editor-title").textContent = id ? "编辑商品" : "新建商品";
  const status = byId("product-editor-status");
  alertMessage(status, "正在加载商品表单…", "loading");
  productForm.hidden = true;

  await productMutation;
  try {
    const item = await loadProductVersion(editor);
    if (editor !== productEditor) return;
    const [draft, backup] = await loadFormDrafts(id ? [formKey, `${formKey}:conflict`] : [formKey], item?.name,
      () => editor === productEditor && state.view === "product-editor");
    if (editor !== productEditor) return;
    editor.item = item;
    editor.backup = backup;
    editor.deleted = Boolean(id && !item);
    if (editor.deleted && !draft && !backup) throw new Error("找不到该商品，可能已被删除。");
    if (editor.deleted && !draft) editor.draftKey = editor.backupKey;
    showProductVersion(editor, draft ?? (editor.deleted ? backup : undefined));
  } catch (error) {
    if (editor !== productEditor) return;
    alertMessage(status, error.message, "destructive");
  }
}

function showProductVersion(editor, draft) {
  editor.draftField = null;
  editor.revision = draft ? (draft.revision ?? 0) : (editor.item?.revision ?? 0);
  editor.conflict = Boolean(editor.id && editor.revision !== editor.item?.revision);
  prepareProduct(editor.item, draft);
  restoreDraftFields(productForm, "[name]", draft?.fields);
  alertMessage(byId("product-editor-status"));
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

const draftInputDelay = 300;

function markProductDraftDirty(event) {
  const editor = productEditor;
  const field = event?.target;
  // File changes are recorded by the upload control after validation.
  if (!editor || productForm.hidden || field?.type === "file") return;

  // Start single edits immediately. Coalesce consecutive keystrokes in the same field.
  const typing = field && field === editor.draftField && event.timeStamp - editor.inputTime < draftInputDelay;
  editor.draftField = field;
  editor.inputTime = event?.timeStamp;
  if (!typing) {
    if (editor.timer !== null) cancelProductDraftTimer(editor);
    writeProductDraft(editor.draftKey, readProductDraft());
    return;
  }
  if (editor.timer === null) window.addEventListener("beforeunload", flushProductDraft);
  else clearTimeout(editor.timer);
  editor.timer = setTimeout(flushProductDraft, draftInputDelay);
}

function cancelProductDraftTimer(editor) {
  clearTimeout(editor.timer);
  editor.timer = null;
  window.removeEventListener("beforeunload", flushProductDraft);
}

function flushProductDraft() {
  const editor = productEditor;
  if (!editor || editor.timer === null) return;
  cancelProductDraftTimer(editor);
  writeProductDraft(editor.draftKey, readProductDraft());
}

async function writeProductDraft(key, value) {
  // Keep the latest value available while IndexedDB commits, including on immediate re-entry.
  unsavedDrafts.set(key, value);
  try {
    await saveDraft(key, value);
    if (unsavedDrafts.get(key) === value) unsavedDrafts.delete(key);
    return true;
  } catch {
    if (value !== undefined && unsavedDrafts.get(key) === value && productEditor?.draftKey === key &&
        state.view === "product-editor" && !workspace.hidden) {
      notice("草稿暂存在当前页面，无法保存到浏览器", true);
    }
    return false;
  }
}

function closeProductEditor() {
  if (!productEditor) return;
  skuSorting.cancel();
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
  if (!showingBackup && editor.backup && !await confirmAction({
    title: "替换保留的草稿？", description: "当前的冲突草稿将覆盖之前保留的草稿。", action: "替换草稿",
  })) return;
  if (editor !== productEditor || productMutation || editor.switching) return;
  const status = byId("product-editor-status");
  editor.switching = true;
  skuSorting.cancel();
  productForm.inert = true;
  refreshImageUploads();
  try {
    flushProductDraft();
    const item = await loadProductVersion(editor);
    if (editor !== productEditor) return;
    if (!item) {
      editor.deleted = true;
      renderProductConflict(editor);
      return;
    }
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
    alertMessage(status, error.message, "destructive");
  } finally {
    editor.switching = false;
    if (editor === productEditor) productForm.inert = false;
  }
});

byId("view-conflict-draft").addEventListener("click", async () => {
  const editor = productEditor;
  if (!editor || productMutation || editor.switching) return;
  editor.switching = true;
  skuSorting.cancel();
  productForm.inert = true;
  refreshImageUploads();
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
  const formKey = `${dialog.id}:${item?.id ?? item?.currency ?? "new"}`;
  const current = () => sequence === dialogOpenRequest && !workspace.hidden;
  let draft;
  try {
    [draft] = await loadFormDrafts([formKey], item?.name ?? item?.currency, current);
  } catch (error) {
    if (current()) notice(error.message, true);
    return;
  }
  if (!current() || hasModal()) return;

  const focus = prepare(item, draft);
  restoreDraftFields(dialog, "[name]", draft?.fields);
  if (dialog === rateDialog) syncRateFields();
  dialogDrafts.set(dialog, { key: workspaceDraftKey(formKey), dirty: false, revision: draft ? draft.revision : item?.revision });
  openFormDialog(dialog, focus);
  dialog.querySelector(".dialog-body").scrollTop = 0;
}

function markDraftDirty(dialog) {
  const draft = dialogDrafts.get(dialog);
  if (draft) draft.dirty = true;
}

function closeDialog(dialog, { discardDraft = false } = {}) {
  const draft = dialogDrafts.get(dialog);
  if (draft?.closing) return draft.closing;
  if (!isFormDialogOpen(dialog)) return;

  const close = () => {
    dialogDrafts.delete(dialog);
    dialog.inert = false;
    closeFormDialog(dialog);
  };
  if (draft?.discardIfUnchanged && !draft.dirty) discardDraft = true;
  if (!draft || (!discardDraft && !draft.dirty)) {
    close();
    return;
  }

  const value = discardDraft ? undefined : { fields: readDraftFields(dialog, "[name]") };
  if (value && dialog === rateDialog) value.fields.autoSync = rateAutoSync;
  if (value && dialog === shippingMarkDialog) value.revision = draft.revision;
  dialog.inert = true;
  draft.closing = saveDraft(draft.key, value)
    .then(() => unsavedDrafts.delete(draft.key))
    .catch(() => {
      unsavedDrafts.set(draft.key, value);
      notice(discardDraft ? "无法清除此浏览器中的表单草稿" : "草稿暂存在当前页面，无法保存到浏览器", true);
    })
    .finally(close);
  return draft.closing;
}

function setButtonBusy(button, busy) {
  if (busy) button.setAttribute("aria-busy", "true");
  else button.removeAttribute("aria-busy");
}

async function submitForm(form, errorElement, handler, control = form.querySelector('button[type="submit"]')) {
  if (form.dataset.busy) return;
  form.dataset.busy = "true";
  const buttons = Array.from(form.querySelectorAll("button:not(:disabled)"))
    .filter((button) => !button.closest("[data-image-upload]"));
  buttons.forEach((element) => { element.disabled = true; });
  if (form === productForm) refreshImageUploads();
  if (control) setButtonBusy(control, true);
  message(errorElement);
  try {
    await handler();
  } catch (error) {
    message(errorElement, error.message);
  } finally {
    delete form.dataset.busy;
    if (form === productForm) refreshImageUploads();
    if (control) setButtonBusy(control, false);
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
  const { id, name, categoryId, category, updatedAt, revision } = item;
  const summary = { id, name, categoryId, category, updatedAt, revision, coverId: item.images[0] ?? 0,
    skus: item.skus.map(({ code, name, cost, overrides }) => ({
      code, name, cost, unitsPerCarton: overrides?.unitsPerCarton ?? item.logistics.unitsPerCarton,
    })) };
  setProducts(upsert(state.products, summary, productSort));
  state.productPage = 0;
}

function categorySort(left, right) {
  return left.name.localeCompare(right.name, "zh-CN") || left.id - right.id;
}

function marketSort(left, right) {
  return left.name.localeCompare(right.name) || left.platform.localeCompare(right.platform) || left.id - right.id;
}

function hasModal() {
  return Boolean(document.querySelector('[data-slot="dialog-content"], [data-slot="alert-dialog-content"]'));
}

function canOpenCommandPalette() {
  return !workspace.hidden && !skuSorting.dragging && !hasModal();
}

function openCommandPalette(opener = document.activeElement) {
  if (!canOpenCommandPalette()) return false;
  closeCatalogPicker();
  closePurchaseDatePickers();
  navigation.close();
  commandPalette.show(opener);
  dialogOpenRequest++;
  return true;
}

function isComposingKey(event) {
  return event.isComposing || event.keyCode === 229;
}

document.addEventListener("keydown", (event) => {
  if (event.defaultPrevented || isComposingKey(event) || event.key.toLowerCase() !== "k" ||
      event.metaKey === event.ctrlKey || event.altKey || event.shiftKey) return;
  if (event.repeat) {
    if (commandPalette.open || canOpenCommandPalette()) event.preventDefault();
    return;
  }
  if (commandPalette.open) commandPalette.close(true);
  else if (!openCommandPalette()) return;
  event.preventDefault();
});

for (const id of ["product-back", "product-cancel"]) {
  byId(id).addEventListener("click", (event) => {
    if (isPlainClick(event) && productEditor?.returnHref === "#pricing") returnToProductList();
  });
}
document.addEventListener("click", (event) => {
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
    case "new-category": openDialog(categoryDialog, prepareCategory); break;
    case "edit-category": openDialog(categoryDialog, prepareCategory, state.categories.find((item) => item.id === id)); break;
    case "new-shipping-mark": openDialog(shippingMarkDialog, prepareShippingMark); break;
    case "edit-shipping-mark": openDialog(shippingMarkDialog, prepareShippingMark, shippingMarkState.items.get(id)); break;
    case "new-market": openDialog(marketDialog, prepareMarket); break;
    case "edit-market": openDialog(marketDialog, prepareMarket, state.markets.find((item) => item.id === id)); break;
    case "new-rate": openDialog(rateDialog, prepareRate); break;
    case "edit-rate": openDialog(rateDialog, prepareRate, state.rates.find((rate) => rate.currency === target.dataset.id)); break;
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
  skuSorting.cancel();
  const [block] = appendSKUs([{}]);
  if (!block) return;
  markProductDraftDirty();
  block.querySelector('[data-sku="code"]').focus();
});
skuTable.addEventListener("click", (event) => {
  const block = event.target.closest(".sku-block");
  if (!block) return;
  if (!event.target.closest("[data-remove-sku]") || skuRows.length <= 1) return;
  skuSorting.cancel();
  disposeSKURow(block);
  skuRows.splice(skuRows.findIndex(({ element }) => element.current === block), 1);
  renderSKURows();
  skuSorting.refresh();
  markProductDraftDirty();
  byId("add-sku").focus();
});
productForm.elements.categoryId.addEventListener("input", (event) => event.target.setCustomValidity(""));
productForm.addEventListener("input", markProductDraftDirty);
window.addEventListener("pagehide", flushProductDraft);
document.addEventListener("visibilitychange", () => {
  if (document.hidden) {
    skuSorting.cancel();
    flushProductDraft();
  }
});

productForm.addEventListener("invalid", (event) => {
  const overrides = event.target.closest(".sku-overrides");
  if (overrides) setSKUOverridesOpen(overrides.closest(".sku-block"), true);
}, true);

for (const type of ["dragover", "drop"]) {
  document.addEventListener(type, (event) => {
    if (event.defaultPrevented || state.view !== "product-editor" || productForm.hidden || !isFileDrag(event)) return;
    event.preventDefault();
    if (event.type === "dragover") event.dataTransfer.dropEffect = "none";
  });
}

function copyProduct(id, control) {
  if (productMutation) return;
  control.disabled = true;
  setButtonBusy(control, true);
  notice("正在复制商品…");
  productMutation = request(`/products/${id}/copy`, { method: "POST" }).then((item) => {
    if (workspace.hidden) return;
    state.productRequest++;
    updateProductSummary(item);
    if (state.view === "products") {
      history.pushState(null, "", `#products/${item.id}/edit`);
      navigate(true);
      notifySuccess("商品已复制");
    } else render();
  }).catch((error) => {
    if (!workspace.hidden && state.view === "products") notice(error.message, true);
  }).finally(() => {
    setButtonBusy(control, false);
    control.disabled = false;
    productMutation = undefined;
  });
}

function mutateProduct(mutation, success, selectForPricing = false) {
  const editor = productEditor;
  if (!editor || productMutation || editor.switching) return;
  skuSorting.cancel();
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
        if (state.view === "product-editor") {
          window.scrollTo(0, 0);
          byId("product-conflict").querySelector("button:not([hidden])")?.focus({ preventScroll: true });
        }
      }
      throw error;
    }
    state.productRequest++;
    if (item) updateProductSummary(item);
    else {
      setProducts(state.products.filter((product) => product.id !== editor.id));
      archiveSelection.delete(editor.id);
    }
    if (editor === productEditor) cancelProductDraftTimer(editor);
    const draftCleared = await writeProductDraft(editor.draftKey);
    if (!item && editor.backup) await writeProductDraft(editor.backupKey);
    if (workspace.hidden) return;
    if (editor === productEditor) {
      if (selectForPricing && editor.returnHref === "#pricing") {
        state.selectedProduct = item.id;
        state.quoteQuery = "";
      }
      if (location.hash === `#${editor.hash}`) {
        returnToProductList();
        history.replaceState(null, "", editor.returnHref);
        navigate(true);
        if (draftCleared) notifySuccess(success);
        else notice(`${success}，但无法清除此浏览器中的表单草稿`, true);
        return;
      }
      if (activeTab !== "products") {
        returnToProductList();
        renderWorkspaceTabs();
      }
    }
    render();
  }, selectForPricing ? undefined : byId("delete-product")).finally(() => {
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
    setCategories(upsert(state.categories, item, categorySort));
    await closeDialog(categoryDialog, { discardDraft: true });
    render();
    notifySuccess("分类已保存");
  });
});

function syncRateFields() {
  rateForm.elements.manualRate.required = !rateAutoSync;
}

function renderRateAutoSync() {
  rateAutoSyncRoot.render(createElement(Field, { className: "tw:mt-3 tw:min-h-compact tw:gap-2", orientation: "horizontal" },
    createElement(Checkbox, {
      id: "rate-auto-sync-control",
      checked: rateAutoSync,
      onCheckedChange(checked) {
        rateAutoSync = checked;
        syncRateFields();
        markDraftDirty(rateDialog);
        renderRateAutoSync();
      },
    }),
    createElement(FieldLabel, { className: "tw:cursor-pointer", htmlFor: "rate-auto-sync-control" }, "自动同步"),
  ));
}

rateForm.addEventListener("submit", (event) => {
  event.preventDefault();
  submitForm(rateForm, byId("rate-error"), async () => {
    const { currency, manualRate } = rateForm.elements;
    const code = currency.value.trim().toUpperCase();
    if (!currency.readOnly && state.rates.some((rate) => rate.currency === code)) {
      throw new Error("该币种已存在，请在汇率列表中编辑");
    }
    ++state.rateRequest;
    const rate = await request(`/exchange-rates/${encodeURIComponent(code)}`, {
      method: "PUT", body: { manualRate: manualRate.value ? manualRate.valueAsNumber : null, autoSync: rateAutoSync },
    });
    state.rates = [...state.rates.filter((item) => item.currency !== rate.currency), rate]
      .sort((left, right) => left.currency.localeCompare(right.currency));
    await closeDialog(rateDialog, { discardDraft: true });
    render();
    notifySuccess("汇率已保存");
  });
});

syncRates.addEventListener("click", async () => {
  if (state.syncingRates || rateForm.dataset.busy) return;
  const sequence = ++state.rateRequest;
  state.syncingRates = true;
  syncRates.disabled = true;
  setButtonBusy(syncRates, true);
  notice();
  try {
    const rates = await request("/exchange-rates/sync", { method: "POST" });
    if (sequence !== state.rateRequest || workspace.hidden) return;
    state.rates = rates;
    const updated = rates.some((rate) => rate.autoSync && rate.attemptedAt > rate.syncedAt);
    if (state.view === "rates") {
      if (updated) notice("同步结束，部分币种未更新。");
      else notifySuccess("汇率已同步");
    }
  } catch (error) {
    if (sequence === state.rateRequest && !workspace.hidden && state.view === "rates") notice(error.message, true);
  } finally {
    state.syncingRates = false;
    setButtonBusy(syncRates, false);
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
    notifySuccess("市场配置已保存");
  });
});

byId("load-latest-shipping-mark").addEventListener("click", async () => {
  const item = shippingMarkState.editing;
  if (!await confirmAction({
    title: "载入最新内容？", description: "当前草稿中的名称和文本将被最新版本替换。", action: "替换草稿",
  })) return;
  if (!isFormDialogOpen(shippingMarkDialog) || item !== shippingMarkState.editing) return;
  const draft = dialogDrafts.get(shippingMarkDialog);
  draft.revision = item.revision;
  draft.dirty = false;
  draft.discardIfUnchanged = true;
  prepareShippingMark(item).focus();
});

function mutateShippingMark(method, body) {
  const item = shippingMarkState.editing;
  submitForm(shippingMarkForm, byId("shipping-mark-error"), async () => {
    let path = item ? `${shippingMarksPath}/${item.id}` : shippingMarksPath;
    if (method === "DELETE") path += `?revision=${item.revision}`;
    let saved;
    try {
      saved = await request(path, { method, body });
    } catch (error) {
      if (!item || error.status !== 409 || error.field !== "revision") throw error;
      if (!await loadShippingMarks()) throw new Error("唛头已变更，读取最新配置失败，请重试。");
      const latest = shippingMarkState.items.get(item.id);
      if (!latest) {
        showShippingMarkConflict(null);
        byId("delete-shipping-mark").hidden = true;
        byId("save-shipping-mark").hidden = true;
        throw new Error("该唛头已在其他窗口删除。请复制需要保留的内容，关闭后可添加新唛头。");
      }
      shippingMarkState.editing = latest;
      showShippingMarkConflict(latest);
      message(byId("shipping-mark-error"), method === "DELETE" ? "唛头已更新，本次未删除。" : "唛头已更新，本次未保存。");
      byId("shipping-mark-conflict").focus({ preventScroll: true });
      return;
    }
    if (workspace.hidden) return;
    shippingMarkState.sequence++;
    if (method === "DELETE") shippingMarkState.items.delete(item.id);
    else shippingMarkState.items.set(saved.id, saved);
    syncPurchaseMarks();
    await closeDialog(shippingMarkDialog, { discardDraft: true });
    if (!workspace.hidden && state.view === "shipping-mark") {
      renderShippingMarks();
      notifySuccess(method === "DELETE" ? "唛头已删除" : "唛头已保存");
    }
  }, method === "DELETE" ? byId("delete-shipping-mark") : undefined);
}

shippingMarkForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  if (byId("save-shipping-mark").hidden || shippingMarkForm.dataset.busy) return;
  const item = shippingMarkState.editing;
  if (item && dialogDrafts.get(shippingMarkDialog).revision !== item.revision && !await confirmAction({
    title: "覆盖最新唛头？", description: `将用当前表单中的名称和文本替换「${item.name}」的最新内容。`, action: "确认覆盖",
  })) return;
  if (!isFormDialogOpen(shippingMarkDialog) || item !== shippingMarkState.editing) return;
  const { name, text } = shippingMarkForm.elements;
  mutateShippingMark(item ? "PUT" : "POST", { name: name.value, text: text.value, revision: item?.revision });
});
byId("delete-shipping-mark").addEventListener("click", async () => {
  const item = shippingMarkState.editing;
  if (!item || !await confirmAction({
    title: "删除唛头？", description: `将删除「${item.name}」及其本地草稿。此操作无法撤销。`, action: "删除唛头",
  })) return;
  if (isFormDialogOpen(shippingMarkDialog) && item === shippingMarkState.editing) mutateShippingMark("DELETE");
});
byId("shipping-mark-retry").addEventListener("click", loadShippingMarks);

byId("delete-product").addEventListener("click", async () => {
  const editor = productEditor;
  if (!editor?.item || !await confirmAction({
    title: "删除商品？", description: `将删除「${editor.item.name}」及其 SKU 和图片。此操作无法撤销。`, action: "删除商品",
  })) return;
  if (editor !== productEditor) return;
  mutateProduct((id) => request(`/products/${id}?revision=${editor.revision}`, { method: "DELETE" }), "商品已删除");
});

byId("delete-category").addEventListener("click", async () => {
  const item = state.categories.find((entry) => entry.id === state.categoryId);
  if (!item || !await confirmAction({
    title: "删除商品分类？", description: `将删除分类「${item.name}」。`, action: "删除分类",
  })) return;
  if (!isFormDialogOpen(categoryDialog) || state.categoryId !== item.id) return;
  submitForm(categoryForm, byId("category-error"), async () => {
    await request(`/categories/${item.id}`, { method: "DELETE" });
    setCategories(state.categories.filter((entry) => entry.id !== item.id));
    await closeDialog(categoryDialog, { discardDraft: true });
    render();
    notifySuccess("分类已删除");
  }, byId("delete-category"));
});

byId("delete-market").addEventListener("click", async () => {
  const profile = state.markets.find((market) => market.id === state.marketId);
  if (!profile || !await confirmAction({
    title: "删除定价配置？", description: `将删除「${profile.name} / ${profile.platform}」的定价配置。`, action: "删除配置",
  })) return;
  if (!isFormDialogOpen(marketDialog) || state.marketId !== profile.id) return;
  submitForm(marketForm, byId("market-error"), async () => {
    await request(`/markets/${profile.id}`, { method: "DELETE" });
    state.markets = state.markets.filter((market) => market.id !== profile.id);
    await closeDialog(marketDialog, { discardDraft: true });
    render();
    notifySuccess("市场配置已删除");
  }, byId("delete-market"));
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
byId("mcp-generate").addEventListener("click", async () => {
  if (mcpState.source === "managed" && !await confirmAction({
    title: "重新生成 token？", description: "重新生成后，旧 token 将立即失效。", action: "重新生成",
  })) return;
  updateMCP("POST");
});
byId("mcp-revoke").addEventListener("click", async () => {
  if (await confirmAction({
    title: "撤销 token 并关闭 MCP？", description: "使用该 token 的客户端将无法继续连接。", action: "撤销 token",
  })) updateMCP("DELETE");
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
  setButtonBusy(submit, true);
  message(byId("login-error"));
  try {
    await request("/session", { method: "POST", body: { code: form.elements.code.value } });
    form.reset();
    await start();
  } catch (error) {
    message(byId("login-error"), error.message);
  } finally {
    setButtonBusy(submit, false);
    submit.disabled = false;
  }
});

async function logout() {
  try {
    await request("/session", { method: "DELETE" });
    await showLogin();
  } catch (error) {
    notice(error.message, true);
  }
}

quoteProduct.addEventListener("change", () => {
  state.selectedProduct = Number(quoteProduct.value);
  state.quoteQuery = "";
  renderPricing();
});
quoteSKU.addEventListener("change", () => {
  state.quoteQuery = quoteSKU.value;
  loadQuotes(state.selectedProduct, state.quoteQuery);
});
byId("add-profit-line").addEventListener("click", () => {
  const line = addProfitLine();
  clearOrderProfitResult();
  catalogPicker(line.querySelector('[name="productId"]')).focus();
});
profitLines.addEventListener("click", (event) => {
  const remove = event.target.closest("[data-remove-profit-line]");
  if (!remove || profitLines.children.length <= 1) return;
  const line = remove.closest(".profit-line");
  const next = line.nextElementSibling || line.previousElementSibling;
  removeEditorLine(line);
  updateProfitLineControls();
  clearOrderProfitResult();
  catalogPicker(next.querySelector('[name="productId"]')).focus();
});
profitLines.addEventListener("change", (event) => {
  if (event.target.name !== "productId") return;
  const line = event.target.closest(".profit-line");
  line.querySelector('[name="skuCode"]').value = "";
  renderLineSKUs(line, true);
  catalogPicker(line.querySelector('[name="skuCode"]')).render();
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
  setButtonBusy(calculateProfit, true);
  alertMessage(status, "正在计算订单利润…", "loading");
  try {
    const result = await request("/order-profit", {
      method: "POST",
      body: {
        currency: settlementCurrency,
        received: received.value,
        marketId: Number(marketId.value),
        extraCostCny: extraCostCny.value || undefined,
        items: Array.from(profitLines.children, profitItem),
      },
    });
    if (sequence !== profitRequest) return;
    showOrderProfit(result, settlementCurrency);
    alertMessage(status);
  } catch (error) {
    if (sequence !== profitRequest) return;
    alertMessage(status, error.message, "destructive");
    if (error.status === 409) refreshProducts();
  } finally {
    if (sequence === profitRequest) {
      calculateProfit.disabled = false;
      setButtonBusy(calculateProfit, false);
    }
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
byId("add-purchase-line").addEventListener("click", () => {
  flushSync(renderPurchaseSkuOptions);
  openFormDialog(purchaseSkuDialog, byId("purchase-sku-search"));
});
purchaseSkuDialog.addEventListener("close", () => purchaseSkuRoot.render(null));

function addSelectedPurchaseSkus(selected) {
  if (!isFormDialogOpen(purchaseSkuDialog)) return;
  if (!selected.length || selected.length + purchaseLineRows().length > maxPurchaseLines) return;
  const lines = createPurchaseLines(selected.map(({ productId, sku }) => ({ productId, skuCode: sku.code })));
  const quantity = lines[0].querySelector('[name="quantity"]');
  purchaseLines.append(...lines);
  purchaseEdited();
  updatePurchaseLineControls();
  closeFormDialog(purchaseSkuDialog);
  quantity.focus();
}
purchaseLines.addEventListener("click", (event) => {
  const remove = event.target.closest("[data-remove-purchase]");
  if (!remove) return;
  const line = remove.closest(".purchase-line");
  const rows = purchaseLineRows();
  const index = rows.indexOf(line);
  const next = rows[index + 1] || rows[index - 1];
  removeEditorLine(line);
  purchaseEdited();
  updatePurchaseLineControls();
  const picker = catalogPicker(next?.querySelector('[name="productId"]'));
  if (picker) picker.focus();
  else (next?.querySelector('[name="quantity"]') || byId("add-purchase-line")).focus();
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
  if (byId("purchase-export-actions").hidden) return;
  setPurchaseExports();
  alertMessage(byId("purchase-load-status"), "采购单有未保存的更改，保存后可导出最新标签或海关清单。");
}

purchaseForm.addEventListener("input", (event) => {
  purchaseEdited();
  if (event.target.name === "shippingMarkId") event.target.setCustomValidity("");
  if (event.target.name === "unitPrice" || event.target.name === "quantity") updatePurchaseTotal();
});
purchaseForm.addEventListener("submit", savePurchase);
byId("import-products").addEventListener("click", () => byId("product-archive-file").click());
byId("product-archive-file").addEventListener("change", (event) => {
  const [file] = event.target.files;
  if (!file) return;
  byId("product-import-filename").textContent = file.name;
  flushSync(() => importConflictRoot.render(createElement(ImportConflictOptions, { key: ++importConflictVersion })));
  openFormDialog(productImportDialog, byId("import-conflict-skip"));
});
productImportForm.addEventListener("submit", (event) => {
  event.preventDefault();
  const archive = new FormData(productImportForm);
  closeFormDialog(productImportDialog);
  transferProducts(archive);
});
productImportDialog.addEventListener("close", () => {
  productImportForm.reset();
  byId("product-import-filename").textContent = "";
});
window.addEventListener("hashchange", () => {
  if (!workspace.hidden) navigate(true);
});
window.setInterval(() => {
  if (workspace.hidden || document.hidden) return;
  if (state.view === "markets") refreshPendingFixedFees();
  if (state.view === "rates") refreshRates();
  if (state.view === "pricing" && state.selectedProduct && quoteSKU.value) {
    loadQuotes(state.selectedProduct, quoteSKU.value, true);
  }
}, 60 * 1000);
mountImageUpload(coverUpload);
start().catch((error) => {
  byId("startup").textContent = `无法加载工作台。${error.message}，请刷新页面重试。`;
});
