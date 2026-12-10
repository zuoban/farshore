import { Badge } from "./components/ui/badge.jsx";
import { Button } from "./components/ui/button.jsx";
import { Card } from "./components/ui/card.jsx";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "./components/ui/empty.jsx";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "./components/ui/table.jsx";

const numbers = new Intl.NumberFormat("zh-CN");
const productCountLabel = "关联商品";

export function CategoryList({ categories, products }) {
  const counts = new Map();
  for (const { categoryId } of products) {
    counts.set(categoryId, (counts.get(categoryId) ?? 0) + 1);
  }

  return (
    <Card>
      <div className="tw:flex tw:min-h-16 tw:items-center tw:px-3 tw:py-3 tw:min-[481px]:px-4 tw:min-[761px]:px-6">
        <h2 id="category-list-title">
          全部分类<Badge variant="secondary" className="tw:ml-2 tw:border-0 tw:text-[13px] tw:text-muted tw:tabular-nums">
            {numbers.format(categories.length)} 项
          </Badge>
        </h2>
      </div>
      {categories.length ? (
        <Table role="table" containerProps={{
          className: "table-wrap", role: "region", "aria-labelledby": "category-list-title", tabIndex: 0,
        }}>
          <TableHeader role="rowgroup">
            <TableRow role="row">
              <TableHead scope="col">分类名称</TableHead>
              <TableHead scope="col" className="numeric">{productCountLabel}</TableHead>
              <TableHead scope="col" className="actions-heading">操作</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody role="rowgroup">
            {categories.map(({ id, name }) => (
              <TableRow key={id} role="row">
                <TableHead role="rowheader" scope="row" className="row-heading"><strong>{name}</strong></TableHead>
                <TableCell role="cell" className="numeric">
                  <span className="table-label" aria-hidden="true">{productCountLabel}</span>
                  {numbers.format(counts.get(id) ?? 0)}
                </TableCell>
                <TableCell role="cell" className="row-actions">
                  <Button type="button" variant="ghost" size="sm"
                    data-action="edit-category" data-id={id} aria-label={`编辑分类 ${name}`}>编辑</Button>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      ) : (
        <Empty>
          <EmptyHeader>
            <EmptyTitle as="h3" className="tw:text-[20px] tw:font-semibold">还没有商品分类</EmptyTitle>
            <EmptyDescription as="p" className="tw:text-body">添加后即可在商品表单中选择</EmptyDescription>
          </EmptyHeader>
        </Empty>
      )}
    </Card>
  );
}
