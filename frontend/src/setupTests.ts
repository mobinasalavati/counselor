import '@testing-library/jest-dom/vitest';
import { afterEach } from 'vitest';
import { resetGuideSeen } from './lib/guideSeen';

afterEach(() => resetGuideSeen());
