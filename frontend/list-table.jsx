import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "./components/ui/table.jsx";
import { cn } from "./lib/utils.js";

export function ListTable({ columns, bodyId, children, ...region }) {
  return (
    <Table role="table" containerProps={{ className: "table-wrap", role: "region", tabIndex: 0, ...region }}>
      <TableHeader role="rowgroup">
        <TableRow role="row">
          {columns.map(({ label, numeric, action, headClassName }) => (
            <TableHead key={label} scope="col" className={cn(numeric && "numeric", action && "actions-heading", headClassName)}>
              {label}
            </TableHead>
          ))}
        </TableRow>
      </TableHeader>
      <TableBody id={bodyId} role="rowgroup">{children}</TableBody>
    </Table>
  );
}

export function ListRow({ columns, heading, cells = [], selected = false, children }) {
  return (
    <TableRow role="row" data-state={selected ? "selected" : undefined}>
      <TableHead role="rowheader" scope="row" className="row-heading">{heading}</TableHead>
      {cells.map((content, index) => {
        const { label, numeric, action, cellClassName } = columns[index + 1];
        return (
          <TableCell key={label} role="cell" className={cn(numeric && "numeric", action && "row-actions", cellClassName)}>
            {!action && <span className="table-label" aria-hidden="true">{label}</span>}
            {content}
          </TableCell>
        );
      })}
      {children}
    </TableRow>
  );
}
