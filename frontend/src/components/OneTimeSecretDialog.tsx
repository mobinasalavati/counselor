import { CopyButton } from './CopyButton';
import { Modal } from './Modal';

/**
 * Shows a secret (a student PIN) exactly once. The secret lives only in props: nothing is stored, and
 * once the dialog closes the caller drops it. The PIN is Latin digits in a left-to-right run so a
 * screen reader reads it as typed.
 */
export function OneTimeSecretDialog({
  open,
  title,
  secretLabel,
  secret,
  link,
  onClose,
}: {
  open: boolean;
  title: string;
  secretLabel: string;
  secret: string;
  link?: string;
  onClose: () => void;
}) {
  if (!open) return null;
  return (
    <Modal title={title} onClose={onClose}>
      <p className="alert">
        این PIN فقط همین یک بار نمایش داده می‌شود؛ آن را همین حالا به دانش‌آموز بدهید.
      </p>
      <dl className="secret-list">
        <dt>{secretLabel}</dt>
        <dd>
          <bdi dir="ltr" className="secret-value">
            {secret}
          </bdi>{' '}
          <CopyButton text={secret} label={`کپی ${secretLabel}`} />
        </dd>
        {link !== undefined && (
          <>
            <dt>پیوند ورود</dt>
            <dd>
              <bdi dir="ltr" className="secret-value secret-link">
                {link}
              </bdi>{' '}
              <CopyButton text={link} label="کپی پیوند" />
            </dd>
          </>
        )}
      </dl>
      <div className="modal-actions">
        <button
          type="button"
          className="btn btn-primary"
          onClick={onClose}
          data-autofocus
        >
          بستن
        </button>
      </div>
    </Modal>
  );
}
