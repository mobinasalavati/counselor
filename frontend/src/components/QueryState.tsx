import type { UseQueryResult } from '@tanstack/react-query';
import type { ReactNode } from 'react';
import { Link } from 'react-router';
import { AppIcon } from './AppIcon';
import { isApiError, errorMessage } from '../api/errors';

const NOT_FOUND =
  'موردی پیدا نشد؛ ممکن است حذف شده باشد یا به شما تعلق نداشته باشد.';

const DEFAULT_HOME = { to: '/', label: 'بازگشت به داشبورد' };

/**
 * The loading, not-found, error and empty branches of a query; renders `children(data)` otherwise.
 * An error with no data replaces the page; an error with data (a failed refetch) keeps the data and
 * adds a banner with a retry button.
 */
export function QueryState<T>({
  query,
  isEmpty,
  emptyText = 'موردی برای نمایش وجود ندارد.',
  home = DEFAULT_HOME,
  errorText = errorMessage,
  children,
}: {
  query: UseQueryResult<T>;
  isEmpty?: (data: T) => boolean;
  emptyText?: string;
  /** Where the 404 notice links to. */
  home?: { to: string; label: string };
  /** The text of an error banner; the student app passes its own wording. */
  errorText?: (error: unknown) => string;
  children: (data: T) => ReactNode;
}) {
  if (query.isPending) {
    return (
      <div className="page-status" role="status">
        <AppIcon name="book" className="state-icon" />
        در حال بارگذاری…
      </div>
    );
  }
  if (query.isError && query.data === undefined) {
    const err = query.error;
    if (isApiError(err) && err.status === 404) {
      return (
        <div className="page-status">
          <AppIcon name="book" className="state-icon" />
          <p>{NOT_FOUND}</p>
          <Link to={home.to}>{home.label}</Link>
        </div>
      );
    }
    return (
      <div className="page-status">
        <p className="alert" role="alert">
          {errorText(err)}
        </p>
        <button
          type="button"
          className="btn"
          onClick={() => {
            void query.refetch();
          }}
        >
          تلاش دوباره
        </button>
      </div>
    );
  }
  const data = query.data as T;
  // A failed background refetch (an error with data) keeps the data on screen under a retryable
  // banner. The banner and the body always sit in the same two slots, so the body is never remounted
  // (an open edit form or other local state under it survives).
  const banner = query.isError ? (
    <div className="refetch-error">
      <p className="alert" role="alert">
        {errorText(query.error)}
      </p>
      <button
        type="button"
        className="btn"
        disabled={query.isFetching}
        onClick={() => {
          void query.refetch();
        }}
      >
        تلاش دوباره
      </button>
    </div>
  ) : null;
  return (
    <>
      {banner}
      {isEmpty?.(data) ? <p className="page-status">{emptyText}</p> : children(data)}
    </>
  );
}
