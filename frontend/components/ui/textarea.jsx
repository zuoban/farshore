import * as React from "react"
import { cn } from "../../lib/utils.js"

function textareaProps(className) {
  return {
    "data-slot": "textarea",
    className: cn(
      "tw:block tw:min-h-control tw:w-full tw:min-w-0 tw:resize-y tw:rounded-md tw:border tw:border-input tw:bg-background tw:px-3 tw:py-2 tw:text-input tw:shadow-xs tw:transition-[color,box-shadow] tw:outline-none tw:placeholder:text-muted-foreground tw:focus-visible:border-ring tw:focus-visible:ring-[3px] tw:focus-visible:ring-ring/50 tw:disabled:cursor-not-allowed tw:disabled:opacity-50 tw:aria-invalid:border-destructive tw:aria-invalid:ring-destructive/20",
      className
    ),
  }
}

function Textarea({
  className,
  ...props
}) {
  return (
    <textarea
      {...textareaProps(className)}
      {...props}
    />
  )
}

export { Textarea, textareaProps }
