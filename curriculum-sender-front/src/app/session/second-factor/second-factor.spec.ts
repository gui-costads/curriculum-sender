import { TestBed } from '@angular/core/testing';
import { SecondFactor } from './second-factor';

async function render(setup?: { key: string; qr: { size: number; path: string } }) {
  const fixture = TestBed.createComponent(SecondFactor);
  const sent: string[] = [];
  fixture.componentInstance.entered.subscribe((code) => sent.push(code));
  fixture.componentRef.setInput('setup', setup);
  fixture.componentRef.setInput('sending', false);
  await fixture.whenStable();
  const page = fixture.nativeElement as HTMLElement;
  const send = async (code: string) => {
    const input = page.querySelector<HTMLInputElement>('#account-code')!;
    input.value = code;
    input.dispatchEvent(new Event('input'));
    page.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }));
    await fixture.whenStable();
  };
  return { page, sent, send };
}

describe('SecondFactor', () => {
  it('draws the QR code and shows the key in groups, to type by hand', async () => {
    const { page } = await render({
      key: 'ABCDEFGHIJKL',
      qr: { size: 33, path: 'M0 0h7v1h-7z' },
    });
    const svg = page.querySelector('svg')!;
    expect(svg.getAttribute('viewBox')).toBe('-4 -4 41 41'); // the white border readers need
    expect(svg.querySelector('path')!.getAttribute('d')).toBe('M0 0h7v1h-7z');
    expect(page.querySelector('.key')!.textContent).toBe('ABCD EFGH IJKL');
  });

  it('does not offer a setup or show a QR code when there is a second factor', async () => {
    const { page, sent, send } = await render();
    expect(page.querySelector('svg')).toBeNull();
    expect(page.textContent).toContain('código de recuperação');
    await send('');
    expect(sent).toEqual([]);
    expect(page.querySelector('.field-error')).not.toBeNull();
    await send('ABCD-EFGH-IJKL-MNOP');
    expect(sent).toEqual(['ABCD-EFGH-IJKL-MNOP']);
  });
});
