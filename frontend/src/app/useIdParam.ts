import { useParams } from 'react-router';

const CANONICAL_ID = /^[1-9][0-9]*$/;

/**
 * A route id parameter as a number, or `null` when it is not a canonical positive decimal (the same
 * rule as the backend's `resourceID`): no sign, no leading zero, no spaces, within the safe integer range.
 */
export function useIdParam(name: string): number | null {
  const raw = useParams()[name];
  if (raw === undefined || !CANONICAL_ID.test(raw)) return null;
  const value = Number(raw);
  return Number.isSafeInteger(value) ? value : null;
}
