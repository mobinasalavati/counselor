import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError, apiRequest, setUnauthenticatedHandler } from './client';
import { apiError, mockApi } from '../test/mockApi';

async function rejection(p: Promise<unknown>): Promise<ApiError> {
  try {
    await p;
  } catch (e) {
    return e as ApiError;
  }
  throw new Error('expected the request to reject');
}

function stubRaw(res: Response) {
  const fetchMock = vi.fn(async () => res);
  vi.stubGlobal('fetch', fetchMock);
  return fetchMock;
}

describe('apiRequest', () => {
  let setItem: ReturnType<typeof vi.spyOn>;
  let getItem: ReturnType<typeof vi.spyOn>;

  beforeEach(() => {
    setItem = vi.spyOn(Storage.prototype, 'setItem');
    getItem = vi.spyOn(Storage.prototype, 'getItem');
  });

  afterEach(() => {
    // The client must never persist or read anything in web storage.
    expect(setItem).not.toHaveBeenCalled();
    expect(getItem).not.toHaveBeenCalled();
    setItem.mockRestore();
    getItem.mockRestore();
    setUnauthenticatedHandler(null);
    vi.unstubAllGlobals();
  });

  it('sends a GET with exactly the expected fetch arguments and no body', async () => {
    mockApi({ 'GET /dashboard': { json: { today: '2026-10-08', students: [] } } });
    const out = await apiRequest('GET', '/dashboard');
    expect(out).toEqual({ today: '2026-10-08', students: [] });
    expect(fetch).toHaveBeenCalledWith('/api/v1/dashboard', {
      method: 'GET',
      credentials: 'same-origin',
      headers: { Accept: 'application/json' },
    });
  });

  it('sends a JSON body with a Content-Type header', async () => {
    mockApi({ 'POST /auth/login': { json: { id: 1 } } });
    await apiRequest('POST', '/auth/login', { email: 'a@b.c', password: 'x' });
    expect(fetch).toHaveBeenCalledWith('/api/v1/auth/login', {
      method: 'POST',
      credentials: 'same-origin',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      body: JSON.stringify({ email: 'a@b.c', password: 'x' }),
    });
  });

  it('resolves undefined on 204', async () => {
    mockApi({ 'POST /auth/logout': { status: 204 } });
    await expect(apiRequest('POST', '/auth/logout')).resolves.toBeUndefined();
  });

  it('rejects with an ApiError carrying status, code, message and details', async () => {
    mockApi({ 'POST /plans/5/approve': apiError(409, 'plan_empty') });
    const err = await rejection(apiRequest('POST', '/plans/5/approve'));
    expect(err).toBeInstanceOf(ApiError);
    expect(err).toBeInstanceOf(Error);
    expect(err.status).toBe(409);
    expect(err.code).toBe('plan_empty');
    expect(err.message).toBe('پیام آزمایشی سرور');
    expect(err.details).toEqual({});
  });

  it('maps a rejected fetch to network_error with status 0', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')));
    const err = await rejection(apiRequest('GET', '/dashboard'));
    expect(err).toBeInstanceOf(ApiError);
    expect(err.status).toBe(0);
    expect(err.code).toBe('network_error');
  });

  it('maps a non-JSON error body to unexpected_response', async () => {
    stubRaw(
      new Response('<html>Bad gateway</html>', {
        status: 502,
        headers: { 'Content-Type': 'text/html' },
      }),
    );
    const err = await rejection(apiRequest('GET', '/dashboard'));
    expect(err).toBeInstanceOf(ApiError);
    expect(err.status).toBe(502);
    expect(err.code).toBe('unexpected_response');
  });

  it('maps a JSON error body without the envelope to unexpected_response', async () => {
    stubRaw(
      new Response(JSON.stringify({ oops: true }), {
        status: 500,
        headers: { 'Content-Type': 'application/json' },
      }),
    );
    const err = await rejection(apiRequest('GET', '/dashboard'));
    expect(err.status).toBe(500);
    expect(err.code).toBe('unexpected_response');
  });

  it('maps a successful non-JSON body to unexpected_response', async () => {
    stubRaw(
      new Response('<html>app shell</html>', {
        status: 200,
        headers: { 'Content-Type': 'text/html' },
      }),
    );
    const err = await rejection(apiRequest('GET', '/dashboard'));
    expect(err.status).toBe(200);
    expect(err.code).toBe('unexpected_response');
  });

  it('calls the unauthenticated handler once on 401 unauthenticated and still rejects', async () => {
    const handler = vi.fn();
    setUnauthenticatedHandler(handler);
    mockApi({ 'GET /dashboard': apiError(401, 'unauthenticated') });
    await expect(apiRequest('GET', '/dashboard')).rejects.toMatchObject({
      status: 401,
      code: 'unauthenticated',
    });
    expect(handler).toHaveBeenCalledTimes(1);
  });

  it('still rejects with the ApiError when the unauthenticated handler throws', async () => {
    setUnauthenticatedHandler(() => {
      throw new Error('handler blew up');
    });
    mockApi({ 'GET /dashboard': apiError(401, 'unauthenticated') });
    const err = await rejection(apiRequest('GET', '/dashboard'));
    expect(err).toBeInstanceOf(ApiError);
    expect(err.status).toBe(401);
    expect(err.code).toBe('unauthenticated');
  });

  it('does not call the handler on 401 invalid_credentials', async () => {
    const handler = vi.fn();
    setUnauthenticatedHandler(handler);
    mockApi({ 'POST /auth/login': apiError(401, 'invalid_credentials') });
    await expect(apiRequest('POST', '/auth/login', {})).rejects.toMatchObject({
      code: 'invalid_credentials',
    });
    expect(handler).not.toHaveBeenCalled();
  });

  it('calls nothing after the handler is cleared', async () => {
    const handler = vi.fn();
    setUnauthenticatedHandler(handler);
    setUnauthenticatedHandler(null);
    mockApi({ 'GET /dashboard': apiError(401, 'unauthenticated') });
    await expect(apiRequest('GET', '/dashboard')).rejects.toBeInstanceOf(ApiError);
    expect(handler).not.toHaveBeenCalled();
  });
});
