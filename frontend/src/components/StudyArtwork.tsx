/** Images add atmosphere; every meaning and action is available as ordinary text. */
const artwork = {
  photo: ['study-desk.webp', 1000, 563],
  sketch: ['study-sketch.webp', 720, 480],
  counselor: ['counselor-desk-v1.jpg', 1000, 563],
  student: ['student-study-v1.jpg', 1000, 563],
  report: ['daily-report-v1.jpg', 720, 480],
  progress: ['learning-progress-v1.jpg', 720, 480],
} as const;
export function StudyArtwork({ variant = 'sketch', className = '' }: {
  variant?: keyof typeof artwork;
  className?: string;
}) {
  return (
    <img className={`study-artwork study-artwork-${variant} ${className}`}
      src={`/images/${artwork[variant][0]}`}
      width={artwork[variant][1]} height={artwork[variant][2]}
      alt="" aria-hidden="true" decoding="async" loading="lazy" />
  );
}
