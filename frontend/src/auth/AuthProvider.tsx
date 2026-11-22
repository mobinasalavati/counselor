import { useQueryClient } from '@tanstack/react-query';
import {
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
} from 'react';
import { login, logout, me } from '../api/auth';
import { setUnauthenticatedHandler } from '../api/client';
import type { Counselor } from '../api/types';

type Session =
  | { status: 'loading'; counselor: null }
  | { status: 'authenticated'; counselor: Counselor }
  | { status: 'anonymous'; counselor: null; reason: AnonymousReason };

/** Why the session became anonymous: the counselor chose to leave, or the server session is gone. */
export type AnonymousReason = 'signed_out' | 'expired';

export interface AuthValue {
  status: Session['status'];
  counselor: Counselor | null;
  /** Set only while `status` is `'anonymous'`. */
  anonymousReason: AnonymousReason | null;
  signIn(email: string, password: string): Promise<void>;
  signOut(): Promise<void>;
}

const AuthContext = createContext<AuthValue | null>(null);

/**
 * Holds who is signed in. The session lives only in the server cookie: the counselor is re-read from
 * `/auth/me` on load, and nothing is written to web storage.
 */
export function AuthProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient();
  const [session, setSession] = useState<Session>({
    status: 'loading',
    counselor: null,
  });

  useEffect(() => {
    let active = true;
    me().then(
      (counselor) => {
        if (active) setSession({ status: 'authenticated', counselor });
      },
      () => {
        if (active) setSession({ status: 'anonymous', counselor: null, reason: 'expired' });
      },
    );
    return () => {
      active = false;
    };
  }, []);

  // A 401 `unauthenticated` from any request means the session is gone: drop all cached data.
  useEffect(() => {
    setUnauthenticatedHandler(() => {
      queryClient.clear();
      setSession({ status: 'anonymous', counselor: null, reason: 'expired' });
    });
    return () => setUnauthenticatedHandler(null);
  }, [queryClient]);

  const signIn = useCallback(async (email: string, password: string) => {
    await login(email, password);
    // The login reply is the bare profile; `/auth/me` is the one place that also says whether AI is
    // configured, so the session is always built from it (the session cookie is already set).
    const counselor = await me();
    setSession({ status: 'authenticated', counselor });
  }, []);

  const signOut = useCallback(async () => {
    try {
      await logout();
    } catch {
      // The counselor leaves this browser session even when the server could not be told.
    }
    queryClient.clear();
    setSession({ status: 'anonymous', counselor: null, reason: 'signed_out' });
  }, [queryClient]);

  const value = useMemo<AuthValue>(
    () => ({
      status: session.status,
      counselor: session.counselor,
      anonymousReason: session.status === 'anonymous' ? session.reason : null,
      signIn,
      signOut,
    }),
    [session, signIn, signOut],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthValue {
  const value = useContext(AuthContext);
  if (value === null) throw new Error('useAuth must be used inside AuthProvider');
  return value;
}

/**
 * Whether the server has an AI provider configured (`ai_enabled` of the session profile, so no extra
 * request). Counselor pages only render once signed in; the default keeps the controls if that ever
 * were not so.
 */
export function useAiEnabled(): boolean {
  return useAuth().counselor?.ai_enabled ?? true;
}
