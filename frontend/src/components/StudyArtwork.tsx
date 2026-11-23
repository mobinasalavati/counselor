/** Images add atmosphere; every meaning and action is available as ordinary text. */
export function StudyArtwork({ variant = 'sketch', className = '' }: {
  variant?: 'photo' | 'sketch';
  className?: string;
}) {
  return (
    <img className={`study-artwork study-artwork-${variant} ${className}`}
      src={`/images/${variant === 'photo' ? 'study-desk' : 'study-sketch'}.webp`}
      width={variant === 'photo' ? 1000 : 720} height={variant === 'photo' ? 563 : 480}
      alt="" aria-hidden="true" decoding="async" loading="lazy" />
  );
}
