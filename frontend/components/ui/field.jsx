import { cn } from "../../lib/utils.js"

export function Field({ as: Component = "div", className, orientation = "vertical", ...props }) {
  return (
    <Component
      role={Component === "label" ? undefined : "group"}
      data-slot="field"
      data-orientation={orientation}
      className={cn(
        "tw:group/field tw:flex tw:w-full tw:min-w-0 tw:gap-3 tw:data-[invalid=true]:text-destructive",
        orientation === "horizontal" ? "tw:items-center" : "tw:flex-col tw:[&>*]:w-full",
        className
      )}
      {...props}
    />
  );
}

export function FieldLabel({ as: Component = "label", className, ...props }) {
  return (
    <Component
      data-slot="field-label"
      className={cn(
        "tw:group/field-label tw:w-fit tw:leading-snug tw:font-medium tw:group-data-[disabled=true]/field:opacity-50",
        className
      )}
      {...props}
    />
  );
}

export function FieldDescription({ as: Component = "p", className, ...props }) {
  return (
    <Component
      data-slot="field-description"
      className={cn(
        "tw:text-sm tw:leading-normal tw:font-normal tw:text-muted-foreground tw:[&>a]:underline tw:[&>a]:underline-offset-4 tw:[&>a:hover]:text-primary",
        className
      )}
      {...props}
    />
  );
}

export function FieldSet({ className, ...props }) {
  return <fieldset data-slot="field-set" className={cn("tw:flex tw:min-w-0 tw:flex-col tw:gap-6", className)} {...props} />;
}

export function FieldLegend({ className, ...props }) {
  return <legend data-slot="field-legend" className={cn("tw:mb-3 tw:p-0 tw:text-base tw:font-medium", className)} {...props} />;
}
