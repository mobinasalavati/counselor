/** A point of a chart in SVG user units. */
export type Plotted = { x: number; y: number };

/** The contiguous runs of non-null values: a `null` ends the current run (the line is broken there). */
export function segments(values: Array<Plotted | null>): Plotted[][] {
  const runs: Plotted[][] = [];
  let run: Plotted[] = [];
  for (const point of values) {
    if (point === null) {
      if (run.length > 0) runs.push(run);
      run = [];
    } else {
      run.push(point);
    }
  }
  if (run.length > 0) runs.push(run);
  return runs;
}

export function polylinePoints(run: Plotted[]): string {
  return run.map((p) => `${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(' ');
}
