import { Alert } from "./components/ui/alert.jsx";
import { Field, FieldLabel, FieldLegend, FieldSet } from "./components/ui/field.jsx";
import { Input } from "./components/ui/input.jsx";
import { cn } from "./lib/utils.js";

export function EditorField({ id, label, className, children }) {
  return (
    <Field className={cn("tw:gap-1", className)}>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      {children}
    </Field>
  );
}

export function FormError({ id, className }) {
  return <Alert id={id} variant="destructive" className={cn("form-error tw:block", className)} hidden />;
}

export function NumberField({ label, inputMode = "decimal", step = "any", min = 0, ...props }) {
  return (
    <Field as="label" className="tw:gap-1">
      <FieldLabel as="span">{label}</FieldLabel>
      <Input type="number" inputMode={inputMode} step={step} min={min} {...props} />
    </Field>
  );
}

const dimensions = [["length", "长"], ["width", "宽"], ["height", "高"]];

function DimensionFields({ field, label, required }) {
  return (
    <FieldSet className="span-all dimensions">
      <FieldLegend className="tw:mb-1 tw:text-body tw:text-[13px]">{label}</FieldLegend>
      <div className="fields">
        {dimensions.map(([dimension, caption]) => (
          <NumberField key={dimension} label={caption} data-logistics={`${field}.${dimension}`} max={100000} required={required} />
        ))}
      </div>
    </FieldSet>
  );
}

export function LogisticsFields({ required = false }) {
  return (
    <div className="fields logistics-fields">
      <NumberField label="单件重量（kg）" data-logistics="weight" max={100000} required={required} />
      <NumberField label="装箱数（件/箱）" data-logistics="unitsPerCarton" inputMode="numeric" step={1} min={1} max={1000000} required={required} />
      <DimensionFields field="package" label="单件包装（cm）" required={required} />
      <DimensionFields field="carton" label="箱规 · 外箱尺寸（cm）" required={required} />
    </div>
  );
}
