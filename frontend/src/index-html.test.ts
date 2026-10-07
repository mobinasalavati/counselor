import { readFileSync } from 'node:fs';

describe('index.html', () => {
  const html = readFileSync('index.html', 'utf8');

  it('is Persian and right-to-left at the document root', () => {
    expect(html).toMatch(/<html[^>]*\blang="fa"/);
    expect(html).toMatch(/<html[^>]*\bdir="rtl"/);
  });

  it('does not load fonts from a CDN', () => {
    expect(html).not.toMatch(/fonts\.googleapis|cdn\./);
  });
});
