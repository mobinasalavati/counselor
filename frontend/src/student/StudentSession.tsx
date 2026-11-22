import { useQueryClient } from '@tanstack/react-query';
import {
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from 'react';
import { setUnauthenticatedHandler } from '../api/client';
import { getStudentMe, studentLogout, verifyPin } from '../api/student';
import type { StudentProfile } from '../api/types';

type Session =
  | { status: 'loading'; profile: null; reason: null }
  | { status: 'authenticated'; profile: StudentProfile; reason: null }
  | { status: 'anonymous'; profile: null; reason: StudentAnonymousReason };

/** Why the session is anonymous: the student chose to leave, or the server session is gone. */
export type StudentAnonymousReason = 'signed_out' | 'expired';

export interface StudentSessionValue {
  status: Session['status'];
  profile: StudentProfile | null;
  /** Set only while `status` is `'anonymous'`. */
  anonymousReason: StudentAnonymousReason | null;
  /** The access token of the link opened in this tab; React state only, never stored anywhere. */
  token: string | null;
  rememberToken(token: string): void;
  signIn(token: string, pin: string): Promise<void>;
  signOut(): Promise<void>;
}

const StudentSessionContext = createContext<StudentSessionValue | null>(null);

const EXPIRED: Session = { status: 'anonymous', profile: null, reason: 'expired' };

/**
 * Holds who is signed in. The session lives only in the `st_session` cookie: the student is re-read
 * from `/s/me` on load. The access token and the profile are plain React state; nothing is written to
 * web storage.
 */
export function StudentSessionProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient();
  const [session, setSession] = useState<Session>({
    status: 'loading',
    profile: null,
    reason: null,
  });
  const [token, setToken] = useState<string | null>(null);
  // Bumped by every sign-in, sign-out and lost session, so the answer to the initial `/s/me` read
  // cannot overwrite a newer state.
  const generation = useRef(0);

  useEffect(() => {
    let active = true;
    const started = generation.current;
    getStudentMe().then(
      (profile) => {
        if (active && generation.current === started) {
          setSession({ status: 'authenticated', profile, reason: null });
        }
      },
      () => {
        if (active && generation.current === started) setSession(EXPIRED);
      },
    );
    return () => {
      active = false;
    };
  }, []);

  // A 401 `unauthenticated` from any request means the session is gone: drop all cached data.
  useEffect(() => {
    setUnauthenticatedHandler(() => {
      generation.current += 1;
      queryClient.clear();
      setSession(EXPIRED);
    });
    return () => setUnauthenticatedHandler(null);
  }, [queryClient]);

  const rememberToken = useCallback((next: string) => setToken(next), []);

  const signIn = useCallback(
    async (nextToken: string, pin: string) => {
      await verifyPin(nextToken, pin);
      // The server now holds this student's cookie. From here on the answer to the initial `/s/me`
      // read (the previous student's profile, or a pending one) must not overwrite the state. A failed
      // verify bumps nothing, so that read still settles the status.
      generation.current += 1;
      // Whatever an earlier student left in the cache must not be shown to this one.
      queryClient.clear();
      let profile: StudentProfile;
      try {
        profile = await getStudentMe();
      } catch (err) {
        // The cookie is the new student's but their profile is unknown: show no profile at all, never
        // the previous student's name. The PIN page shows the error and offers the form again.
        generation.current += 1;
        setToken(nextToken);
        setSession(EXPIRED);
        throw err;
      }
      generation.current += 1;
      setToken(nextToken);
      setSession({ status: 'authenticated', profile, reason: null });
    },
    [queryClient],
  );

  const signOut = useCallback(async () => {
    try {
      await studentLogout();
    } catch {
      // The student leaves this browser session even when the server could not be told.
    }
    generation.current += 1;
    queryClient.clear();
    setSession({ status: 'anonymous', profile: null, reason: 'signed_out' });
  }, [queryClient]);

  const value = useMemo<StudentSessionValue>(
    () => ({
      status: session.status,
      profile: session.profile,
      anonymousReason: session.reason,
      token,
      rememberToken,
      signIn,
      signOut,
    }),
    [session, token, rememberToken, signIn, signOut],
  );

  return (
    <StudentSessionContext.Provider value={value}>
      {children}
    </StudentSessionContext.Provider>
  );
}

export function useStudentSession(): StudentSessionValue {
  const value = useContext(StudentSessionContext);
  if (value === null) {
    throw new Error('useStudentSession must be used inside StudentSessionProvider');
  }
  return value;
}
