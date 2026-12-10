import * as React from "react"
import { cn } from "../../lib/utils.js"

const tableClasses = {
  "table-container": "tw:relative tw:w-full tw:overflow-x-auto",
  table: "tw:w-full tw:border-collapse tw:caption-bottom tw:text-left tw:text-sm tw:tabular-nums",
  "table-header": "tw:[&_tr]:border-b",
  "table-body": "",
  "table-row": "tw:transition-colors tw:hover:bg-rail tw:data-[state=selected]:bg-rail",
  "table-head": "tw:align-middle tw:font-medium tw:text-foreground",
  "table-cell": "tw:align-middle",
}

function tableProps(slot, className) {
  return { "data-slot": slot, className: cn(tableClasses[slot], className) }
}

function Table({
  className,
  containerProps,
  ...props
}) {
  return (
    <div
      {...containerProps}
      {...tableProps("table-container", containerProps?.className)}
    >
      <table
        {...tableProps("table", className)}
        {...props}
      />
    </div>
  )
}

function TableHeader({
  className,
  ...props
}) {
  return (
    <thead
      {...tableProps("table-header", className)}
      {...props}
    />
  )
}

function TableBody({
  className,
  ...props
}) {
  return (
    <tbody
      {...tableProps("table-body", className)}
      {...props}
    />
  )
}

function TableFooter({
  className,
  ...props
}) {
  return (
    <tfoot
      data-slot="table-footer"
      className={cn(
        "tw:border-t tw:bg-muted/50 tw:font-medium tw:[&>tr]:last:border-b-0",
        className
      )}
      {...props}
    />
  )
}

function TableRow({
  className,
  ...props
}) {
  return (
    <tr
      {...tableProps("table-row", className)}
      {...props}
    />
  )
}

function TableHead({
  className,
  ...props
}) {
  return (
    <th
      {...tableProps("table-head", className)}
      {...props}
    />
  )
}

function TableCell({
  className,
  ...props
}) {
  return (
    <td
      {...tableProps("table-cell", className)}
      {...props}
    />
  )
}

function TableCaption({
  className,
  ...props
}) {
  return (
    <caption
      data-slot="table-caption"
      className={cn("tw:mt-4 tw:text-sm tw:text-muted-foreground", className)}
      {...props}
    />
  )
}

export {
  Table,
  TableHeader,
  TableBody,
  TableFooter,
  TableHead,
  TableRow,
  TableCell,
  TableCaption,
}
