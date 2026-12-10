export const numbers = new Intl.NumberFormat("zh-CN", { maximumFractionDigits: 8 });
export const rateDates = new Intl.DateTimeFormat("zh-CN", { dateStyle: "short", timeStyle: "short" });
export const moneyFormats = [0, 1, 2, 3].map((digits) => new Intl.NumberFormat("zh-CN", {
  minimumFractionDigits: digits, maximumFractionDigits: digits,
}));

export const quoteRateSources = {
  fixed: "固定汇率", manual: "手填汇率", manual_fallback: "手填备用", coinbase: "Coinbase", unavailable: "缺少汇率",
};

export function purchaseNumber(id) {
  return `CG-${String(id).padStart(6, "0")}`;
}

export function purchaseMoney(cents) {
  const amount = BigInt(cents);
  return `${moneyFormats[0].format(amount / 100n)}.${String(amount % 100n).padStart(2, "0")}`;
}
