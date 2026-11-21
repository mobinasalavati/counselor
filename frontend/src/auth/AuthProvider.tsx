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
  | { status: 'anonymous'; counselor: null };

export interface AuthValue {
  status: Session['status'];
  counselor: Counselor | null;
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
        if (active) setSession({ status: 'anonymous', counselor: null });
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
      setSession({ status: 'anonymous', counselor: null });
    });
    return () => setUnauthenticatedHandler(null);
  }, [queryClient]);

  const signIn = useCallback(async (email: string, password: string) => {
    const counselor = await login(email, password);
    setSession({ status: 'authenticated', counselor });
  }, []);

  const signOut = useCallback(async () => {
    try {
      await logout();
    } catch {
      // The counselor leaves this browser session even when the server could not be told.
    }
    queryClient.clear();
    setSession({ status: 'anonymous', counselor: null });
  }, [queryClient]);

  const value = useMemo<AuthValue>(
    () => ({
      status: session.status,
      counselor: session.counselor,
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
