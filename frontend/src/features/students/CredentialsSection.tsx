import { useMutation, useQueryClient } from '@tanstack/react-query';
import { type FormEvent, useId, useRef, useState } from 'react';
import { errorMessage, fieldErrors } from '../../api/errors';
import { regenerateToken, setPin } from '../../api/students';
import type { StudentDetail } from '../../api/types';
import { ConfirmDialog } from '../../components/ConfirmDialog';
import { CopyButton } from '../../components/CopyButton';
import { FieldMessage, fieldProps } from '../../components/FieldMessage';
import { toLatinDigits } from '../../lib/digits';
import { invalidateStudent, isPinLocked } from './studentUtils';

const PIN_NOT_4_DIGITS = 'PIN باید ۴ رقم باشد';

/**
 * The student's access: the login link, a random PIN, a chosen PIN and a new link. A generated PIN is
 * handed to `onSecretPin` and shown by the page's `OneTimeSecretDialog`, which sits outside the
 * query-gated subtree so no refetch can unmount it. A PIN never touches web storage or the
 * query/mutation cache: the mutation functions return nothing secret, the chosen PIN is passed
 * through a ref instead of the mutation variables, and `gcTime: 0` drops a settled mutation as soon
 * as nothing observes it.
 */
export function CredentialsSection({
  student,
  onSecretPin,
}: {
  student: StudentDetail;
  onSecretPin: (pin: string) => void;
}) {
  const queryClient = useQueryClient();
  const studentId = student.id;
  const pinInputId = useId();

  const [confirm, setConfirm] = useState<'pin' | 'link' | null>(null);
  const pinToSend = useRef('');
  const [chosenPin, setChosenPin] = useState('');
  const [pinError, setPinError] = useState<string | undefined>();
  const [pinChanged, setPinChanged] = useState(false);
  // A freshly regenerated link, valid for the token it replaced; a newer server value wins.
  const [fresh, setFresh] = useState<{ from: string; path: string } | null>(null);

  const randomPin = useMutation({
    mutationFn: async () => {
      const result = await setPin(studentId);
      // One batch: the confirmation closes as the PIN dialog opens, so focus ends up in the latter.
      if (result.generated) onSecretPin(result.pin);
      setConfirm(null);
    },
    gcTime: 0,
    onSuccess: () => invalidateStudent(queryClient, studentId),
  });

  const chosen = useMutation({
    mutationFn: () => {
      const pin = pinToSend.current;
      pinToSend.current = '';
      return setPin(studentId, pin);
    },
    gcTime: 0,
    onSuccess: async () => {
      setChosenPin('');
      setPinChanged(true);
      await invalidateStudent(queryClient, studentId);
    },
  });

  const newLink = useMutation({
    mutationFn: async () => {
      const result = await regenerateToken(studentId);
      setFresh({ from: student.access_token, path: `/s/${result.access_token}` });
    },
    gcTime: 0,
    onSuccess: async () => {
      setConfirm(null);
      await invalidateStudent(queryClient, studentId);
    },
  });

  const accessPath =
    fresh !== null && fresh.from === student.access_token
      ? fresh.path
      : student.access_path;
  const link = `${window.location.origin}${accessPath}`;

  function cancelConfirm() {
    setConfirm(null);
    randomPin.reset();
    newLink.reset();
  }

  function submitChosenPin(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (chosen.isPending) return;
    setPinChanged(false);
    const pin = toLatinDigits(chosenPin).trim();
    if (!/^[0-9]{4}$/.test(pin)) {
      setPinError(PIN_NOT_4_DIGITS);
      return;
    }
    setPinError(undefined);
    pinToSend.current = pin;
    chosen.mutate();
  }

  if (student.is_archived) {
    return (
      <section aria-labelledby="credentials-heading" className="card section">
        <h2 id="credentials-heading">دسترسی دانش‌آموز</h2>
        <p className="muted">
          دانش‌آموز بایگانی‌شده است؛ PIN و لینک او را نمی‌توان تغییر داد.
        </p>
      </section>
    );
  }

  const serverPinError = fieldErrors(chosen.error).pin;
  const pinMessage = pinError ?? serverPinError;
  const pinGeneralError =
    chosen.error && serverPinError === undefined ? errorMessage(chosen.error) : undefined;

  return (
    <section aria-labelledby="credentials-heading" className="card section">
      <h2 id="credentials-heading">دسترسی دانش‌آموز</h2>

      <div className="cred-block">
        <h3>پیوند ورود</h3>
        <p>
          <bdi dir="ltr" className="secret-link">
            {link}
          </bdi>{' '}
          <CopyButton text={link} label="کپی پیوند" />
        </p>
        <p>
          <button
            type="button"
            className="btn"
            disabled={newLink.isPending}
            onClick={() => setConfirm('link')}
          >
            ساخت لینک جدید
          </button>
        </p>
      </div>

      <div className="cred-block">
        <h3>PIN</h3>
        {isPinLocked(student.pin_locked_until) && (
          <p>
            <span className="badge badge-locked">PIN قفل است</span>
          </p>
        )}
        <p>
          <button
            type="button"
            className="btn"
            disabled={randomPin.isPending}
            onClick={() => setConfirm('pin')}
          >
            PIN تصادفی جدید
          </button>
        </p>
        <form className="form pin-form" onSubmit={submitChosenPin} noValidate>
          <div className="field">
            <label htmlFor={pinInputId}>PIN دلخواه</label>
            <input
              {...fieldProps(pinInputId, pinMessage)}
              type="text"
              inputMode="numeric"
              autoComplete="off"
              dir="ltr"
              value={chosenPin}
              onChange={(e) => {
                setChosenPin(e.target.value);
                setPinError(undefined);
                setPinChanged(false);
              }}
            />
            <FieldMessage id={pinInputId} message={pinMessage} />
            <p className="muted hint">
              PIN باید ۴ رقم باشد. با تعیین PIN، نشست‌های دانش‌آموز بسته و قفل PIN برداشته
              می‌شود.
            </p>
          </div>
          {pinGeneralError && (
            <p className="alert" role="alert">
              {pinGeneralError}
            </p>
          )}
          <div>
            <button type="submit" className="btn" disabled={chosen.isPending}>
              تعیین PIN
            </button>
          </div>
          <p className="notice-inline" role="status">
            {pinChanged ? 'PIN تغییر کرد' : ''}
          </p>
        </form>
      </div>

      <ConfirmDialog
        open={confirm === 'pin'}
        title="ساخت PIN تصادفی جدید"
        confirmLabel="تأیید و ساخت PIN"
        busy={randomPin.isPending}
        error={randomPin.error ? errorMessage(randomPin.error) : undefined}
        onConfirm={() => randomPin.mutate()}
        onCancel={cancelConfirm}
      >
        <p>
          یک PIN تصادفی ساخته می‌شود و PIN قبلی از کار می‌افتد. نشست‌های دانش‌آموز بسته می‌شود و
          قفل PIN برداشته می‌شود. PIN جدید فقط یک بار نمایش داده می‌شود.
        </p>
      </ConfirmDialog>

      <ConfirmDialog
        open={confirm === 'link'}
        title="ساخت لینک جدید"
        confirmLabel="تأیید و ساخت لینک"
        tone="danger"
        busy={newLink.isPending}
        error={newLink.error ? errorMessage(newLink.error) : undefined}
        onConfirm={() => newLink.mutate()}
        onCancel={cancelConfirm}
      >
        <p>
          لینک قبلی دیگر کار نمی‌کند و نشست‌های دانش‌آموز بسته می‌شود. لینک جدید را باید دوباره به
          دانش‌آموز بدهید.
        </p>
      </ConfirmDialog>
    </section>
  );
}
