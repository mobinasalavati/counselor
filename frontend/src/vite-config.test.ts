import { describe, expect, it } from 'vitest';
import config from '../vite.config';

type ProxyEntry = { target: string; changeOrigin: boolean };

const proxy = (config.server?.proxy ?? {}) as Record<string, ProxyEntry>;

describe('vite dev proxy', () => {
  it('proxies the API and only the backend-owned student paths', () => {
    expect(Object.keys(proxy)).toEqual([
      '/api/v1',
      '^/s/[^/]+/verify-pin$',
      '^/s/logout$',
    ]);
  });

  it('matches verify-pin and logout but never the PIN page itself', () => {
    const [, verifyKey, logoutKey] = Object.keys(proxy) as [string, string, string];
    const verify = new RegExp(verifyKey);
    const logout = new RegExp(logoutKey);
    expect(verify.test('/s/abc/verify-pin')).toBe(true);
    expect(verify.test('/s/abc')).toBe(false);
    expect(logout.test('/s/logout')).toBe(true);
    expect(logout.test('/s/logout/x')).toBe(false);
    expect(logout.test('/s/abc')).toBe(false);
  });

  it('shares the API target and changes the origin on every entry', () => {
    const api = proxy['/api/v1'] as ProxyEntry;
    for (const entry of Object.values(proxy)) {
      expect(entry.changeOrigin).toBe(true);
      expect(entry.target).toBe(api.target);
    }
  });
});
