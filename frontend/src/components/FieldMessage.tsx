/** A field's error text; its id is `${id}-error`, which `fieldProps` points `aria-describedby` at. */
export function FieldMessage({
  id,
  message,
}: {
  id: string;
  message?: string;
}) {
  if (!message) return null;
  return (
    <p id={`${id}-error`} className="field-error">
      {message}
    </p>
  );
}

/** Props for the input that owns `FieldMessage id={id}`: its id plus the invalid/description wiring. */
export function fieldProps(id: string, message?: string) {
  return {
    id,
    'aria-invalid': !!message,
    'aria-describedby': message ? `${id}-error` : undefined,
  };
}
