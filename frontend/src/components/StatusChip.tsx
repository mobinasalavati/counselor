import type { StatusColor } from '../api/types';
import { COLOR_LABEL } from '../lib/labels';

/** A status as text plus a tint: the color is never the only signal. `null` means not started. */
export function StatusChip({
  color,
  notStartedText = 'شروع نشده',
}: {
  color: StatusColor | null;
  notStartedText?: string;
}) {
  if (color === null) {
    return (
      <span className="chip chip-none" data-color="none">
        {notStartedText}
      </span>
    );
  }
  return (
    <span className={`chip chip-${color}`} data-color={color}>
      {COLOR_LABEL[color]}
    </span>
  );
}
