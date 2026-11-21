import type { UseQueryResult } from '@tanstack/react-query';
import type { ReactNode } from 'react';
import { Link } from 'react-router';
import { isApiError, errorMessage } from '../api/errors';

const NOT_FOUND =
  'موردی پیدا نشد؛ ممکن است حذف شده باشد یا به شما تعلق نداشته باشد.';

/** The loading, not-found, error and empty branches of a query; renders `children(data)` otherwise. */
export function QueryState<T>({
  query,
  isEmpty,
  emptyText = 'موردی برای نمایش وجود ندارد.',
  children,
}: {
  query: UseQueryResult<T>;
  isEmpty?: (data: T) => boolean;
  emptyText?: string;
  children: (data: T) => ReactNode;
}) {
  if (query.isPending) {
    return (
      <div className="page-status" role="status">
        در حال بارگذاری…
      </div>
    );
  }
  if (query.isError) {
    const err = query.error;
    if (isApiError(err) && err.status === 404) {
      return (
        <div className="page-status">
          <p>{NOT_FOUND}</p>
          <Link to="/">بازگشت به داشبورد</Link>
        </div>
      );
    }
    return (
      <div className="page-status">
        <p className="alert" role="alert">
          {errorMessage(err)}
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
  if (isEmpty?.(query.data)) {
    return <p className="page-status">{emptyText}</p>;
  }
  return <>{children(query.data)}</>;
}
