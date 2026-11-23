import { type FormEvent, useEffect, useRef, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router';
import { STUDENT_APP_NAME, useDocumentTitle } from '../app/useDocumentTitle';
import { FieldMessage, fieldProps } from '../components/FieldMessage';
import { RouteNotice } from '../components/RouteNotice';
import { StudyArtwork } from '../components/StudyArtwork';
import { AppIcon } from '../components/AppIcon';
import { toLatinDigits } from '../lib/digits';
import { formatDuration } from '../lib/format';
import { STUDENT_HOME, isAccessToken } from './paths';
import { retryAfterSeconds, studentErrorMessage } from './studentErrors';
import { useStudentSession } from './StudentSession';

const PIN_ID = 'student-pin';

export function PinPage() {
  useDocumentTitle('ورود', STUDENT_APP_NAME);
  const { token = '' } = useParams();
  const { status, profile, rememberToken, signIn } = useStudentSession();
  const navigate = useNavigate();
  const validToken = isAccessToken(token);

  const [pin, setPin] = useState('');
  const [fieldError, setFieldError] = useState<string | undefined>();
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);
  // Design decision 9: the end of a lock (epoch ms) and the clock reading the countdown shows.
  const [lockUntil, setLockUntil] = useState<number | null>(null);
  const [now, setNow] = useState(0);
  const inFlight = useRef(false);
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (validToken) rememberToken(token);
  }, [validToken, token, rememberToken]);

  useEffect(() => {
    if (lockUntil === null) return;
    const timer = setInterval(() => {
      const current = Date.now();
      if (current >= lockUntil) {
        setLockUntil(null);
        setError(null);
      } else {
        setNow(current);
      }
    }, 1000);
    return () => clearInterval(timer);
  }, [lockUntil]);

  if (!validToken) {
    return (
      <main className="student-main student-narrow student-entry" id="main">
        <StudyArtwork />
        <h1>ورود به برنامهٔ مطالعه</h1>
        <p className="alert">این لینک معتبر نیست؛ لینک را دوباره از مشاورتان بگیرید.</p>
      </main>
    );
  }

  const locked = lockUntil !== null;

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (inFlight.current || locked) return;
    const normalized = toLatinDigits(pin).trim();
    if (!/^\d{4}$/.test(normalized)) {
      setFieldError('PIN باید ۴ رقم باشد');
      return;
    }
    inFlight.current = true;
    setPending(true);
    setFieldError(undefined);
    setError(null);
    try {
      await signIn(token, normalized);
      setPin('');
      navigate(STUDENT_HOME, { replace: true });
    } catch (err) {
      setPin('');
      setError(studentErrorMessage(err));
      const wait = retryAfterSeconds(err);
      if (wait !== null) {
        const current = Date.now();
        setNow(current);
        setLockUntil(current + wait * 1000);
      }
      inFlight.current = false;
      setPending(false);
      inputRef.current?.focus();
    }
  }

  return (
    <main className="student-main student-narrow student-entry" id="main">
      <StudyArtwork />
      <p className="eyebrow"><AppIcon name="book" /> یک جای آرام برای برنامه‌های تو</p>
      <h1>ورود به برنامهٔ مطالعه</h1>
      <p className="muted">خوش اومدی؛ برای دیدن برنامه‌ات وارد شو.</p>
      <RouteNotice />
      {status === 'authenticated' && profile !== null && (
        <div className="student-resume">
          <p>{`شما با نام ${profile.name} وارد شده‌اید.`}</p>
          <Link className="btn btn-primary" to={STUDENT_HOME}>
            ادامه
          </Link>
        </div>
      )}
      <form className="card form" onSubmit={onSubmit} noValidate>
        {error !== null && (
          <p className="alert" role="alert">
            {error}
          </p>
        )}
        <div className="field">
          <label htmlFor={PIN_ID}>PIN چهاررقمی</label>
          <input
            {...fieldProps(PIN_ID, fieldError)}
            ref={inputRef}
            className="student-pin-input"
            type="password"
            inputMode="numeric"
            autoComplete="off"
            maxLength={4}
            dir="ltr"
            value={pin}
            onChange={(e) => setPin(e.target.value)}
          />
          <FieldMessage id={PIN_ID} message={fieldError} />
          <p className="muted student-hint">
            پس از ۵ تلاش نادرست، ورود به مدت ۱۵ دقیقه قفل می‌شود.
          </p>
        </div>
        {lockUntil !== null && (
          <p className="student-lock">
            {`زمان باقی‌مانده: ${formatDuration(Math.ceil((lockUntil - now) / 1000))}`}
          </p>
        )}
        <button type="submit" className="btn btn-primary" disabled={pending || locked}>
          <AppIcon name="lock" />{pending ? 'در حال بررسی…' : 'ورود'}
        </button>
      </form>
    </main>
  );
}
