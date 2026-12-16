import { screen } from '@testing-library/react';
import { expect, it } from 'vitest';
import { aReport } from '../test/fixtures';
import { mockApi } from '../test/mockApi';
import { renderWithProviders } from '../test/render';
import { LatestReportFeedback } from './LatestReportFeedback';

it('labels feedback for an older revision even if its cached current flag is true, without writing a review', () => {
  const api = mockApi({});
  renderWithProviders(<LatestReportFeedback report={aReport({ revision: 2, feedback: { current: true, report_revision: 1, review: { report_revision: 1, reaction: 'seen', message: 'خوب بود', counselor_name: 'مشاور', reviewed_at: '2026-10-08T10:00:00Z', updated_at: '2026-10-08T10:00:00Z' } } })} />);
  expect(screen.getByText(/این بازخورد برای نسخهٔ قبلی گزارش است/)).toBeVisible();
  expect(api.calls).toHaveLength(0);
});
