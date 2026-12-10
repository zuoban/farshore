import { cn } from "../../lib/utils.js"
import { Spinner } from "./spinner.jsx"

function Alert({
  className,
  variant = "default",
  ...props
}) {
  return (
    <div
      data-slot="alert"
      data-variant={variant}
      role="alert"
      className={cn(
        "tw:relative tw:grid tw:w-full tw:grid-cols-[0_1fr] tw:items-start tw:gap-y-0.5 tw:rounded-lg tw:border tw:bg-card tw:px-4 tw:py-3 tw:text-sm tw:text-body tw:has-[>svg]:grid-cols-[calc(var(--spacing)*4)_1fr] tw:has-[>svg]:gap-x-3 tw:[&>svg]:size-4 tw:[&>svg]:translate-y-0.5 tw:[&>svg]:text-current",
        "tw:data-[variant=success]:bg-success-soft tw:data-[variant=success]:text-success",
        "tw:data-[variant=destructive]:bg-danger-soft tw:data-[variant=destructive]:text-destructive tw:data-[variant=destructive]:*:data-[slot=alert-description]:text-destructive/90",
        className
      )}
      {...props}
    />
  )
}

function AlertTitle({
  className,
  ...props
}) {
  return (
    <div
      data-slot="alert-title"
      className={cn(
        "tw:col-start-2 tw:line-clamp-1 tw:min-h-4 tw:font-medium tw:tracking-tight",
        className
      )}
      {...props}
    />
  )
}

function StatusAlert({ className, children, ...props }) {
  return (
    <Alert
      role="status"
      className={cn("tw:group/alert tw:flex tw:items-center tw:gap-2 tw:wrap-anywhere", className)}
      {...props}
    >
      <Spinner className="tw:hidden tw:group-data-[variant=loading]/alert:inline-block" />
      <span data-slot="alert-message">{children}</span>
    </Alert>
  )
}

function AlertDescription({
  className,
  ...props
}) {
  return (
    <div
      data-slot="alert-description"
      className={cn(
        "tw:col-start-2 tw:grid tw:justify-items-start tw:gap-1 tw:text-sm tw:text-muted-foreground tw:[&_p]:leading-relaxed",
        className
      )}
      {...props}
    />
  )
}

export { Alert, AlertTitle, AlertDescription, StatusAlert }
