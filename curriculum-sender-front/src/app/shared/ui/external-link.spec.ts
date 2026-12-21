import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { ExternalLink } from './external-link';

@Component({
  imports: [ExternalLink],
  template: `<app-external-link [url]="url" />`,
})
class Host {
  url = '';
}

async function render(url: string) {
  const fixture = TestBed.createComponent(Host);
  fixture.componentInstance.url = url;
  await fixture.whenStable();
  return fixture.nativeElement as HTMLElement;
}

describe('ExternalLink', () => {
  it('links a web address in a new tab without leaking the page', async () => {
    const page = await render('https://jobs.example.com/1');

    const a = page.querySelector<HTMLAnchorElement>('a.external')!;
    expect(a.getAttribute('href')).toBe('https://jobs.example.com/1');
    expect(a.target).toBe('_blank');
    expect(a.rel).toBe('noopener noreferrer');
    expect(a.textContent?.trim()).toBe('https://jobs.example.com/1');
  });

  it('shows anything else as plain text, never as a link', async () => {
    const page = await render('javascript:alert(1)');

    expect(page.querySelector('a')).toBeNull();
    expect(page.textContent).toContain('javascript:alert(1)');
  });
});
