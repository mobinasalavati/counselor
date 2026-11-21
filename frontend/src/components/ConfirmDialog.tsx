import type { ReactNode } from 'react';
import { Modal } from './Modal';

/** A confirm/cancel modal. Focus starts on «انصراف», so Enter never confirms a destructive action by accident. */
export function ConfirmDialog({
  open,
  title,
  confirmLabel,
  tone = 'default',
  busy = false,
  error,
  onConfirm,
  onCancel,
  children,
}: {
  open: boolean;
  title: string;
  confirmLabel: string;
  tone?: 'default' | 'danger';
  busy?: boolean;
  error?: string;
  onConfirm: () => void;
  onCancel: () => void;
  children?: ReactNode;
}) {
  if (!open) return null;
  return (
    <Modal title={title} onClose={onCancel}>
      <div className="modal-body">{children}</div>
      {error && (
        <p className="alert" role="alert">
          {error}
        </p>
      )}
      <div className="modal-actions">
        <button
          type="button"
          className={`btn ${tone === 'danger' ? 'btn-danger' : 'btn-primary'}`}
          onClick={onConfirm}
          disabled={busy}
        >
          {confirmLabel}
        </button>
        <button
          type="button"
          className="btn btn-quiet"
          onClick={onCancel}
          data-autofocus
        >
          انصراف
        </button>
      </div>
    </Modal>
  );
}
