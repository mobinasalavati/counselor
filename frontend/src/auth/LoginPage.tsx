import { type FormEvent, useRef, useState } from 'react';
import { Navigate, useSearchParams } from 'react-router';
import { errorMessage } from '../api/errors';
import { useDocumentTitle } from '../app/useDocumentTitle';
import { useAuth } from './AuthProvider';
import { safeNext } from './safeNext';
import { StudyArtwork } from '../components/StudyArtwork';
import { AppIcon } from '../components/AppIcon';

export function LoginPage() {
  useDocumentTitle('ورود');
  const { status, signIn } = useAuth();
  const [params] = useSearchParams();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);
  const inFlight = useRef(false);

  if (status === 'authenticated') {
    return <Navigate to={safeNext(params.get('next'))} replace />;
  }
  if (status === 'loading') {
    return (
      <div className="page-status" role="status">
        در حال بارگذاری…
      </div>
    );
  }

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (inFlight.current) return;
    inFlight.current = true;
    setPending(true);
    setError(null);
    try {
      await signIn(email, password);
    } catch (err) {
      setError(errorMessage(err));
      setPassword('');
      inFlight.current = false;
      setPending(false);
    }
  }

  return (
    <main className="login" id="main">
      <StudyArtwork />
      <p className="eyebrow"><AppIcon name="book" /> همراه مسیر یادگیری</p>
      <h1>ورود</h1>
      <p className="muted">برای ادامه با حساب مشاور وارد شوید.</p>
      <form className="card form" onSubmit={onSubmit}>
        {error !== null && (
          <p className="alert" role="alert">
            {error}
          </p>
        )}
        <div className="field">
          <label htmlFor="login-email">ایمیل</label>
          <input
            id="login-email"
            type="email"
            name="email"
            autoComplete="username"
            dir="ltr"
            required
            value={email}
            onChange={(e) => setEmail(e.target.value)}
          />
        </div>
        <div className="field">
          <label htmlFor="login-password">رمز عبور</label>
          <input
            id="login-password"
            type="password"
            name="password"
            autoComplete="current-password"
            dir="ltr"
            required
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
        </div>
        <button type="submit" className="btn btn-primary" disabled={pending}>
          <AppIcon name="lock" />{pending ? 'در حال ورود…' : 'ورود'}
        </button>
      </form>
    </main>
  );
}
